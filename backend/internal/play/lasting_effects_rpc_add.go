package play

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/effecttext"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// lastingInput is what AddLastingEffect reads from its request before it opens the transaction:
// the key, the combat, and the combatants the effect is about.
type lastingInput struct {
	key         string
	encounterID string
	targetIDs   []string
	casterID    string
}

// The limits of the saving throw's difficulty class the master may set.
const (
	minEffectDC = 1
	maxEffectDC = 40
)

// parseLastingInput checks the request: the key, the combat, the targets and the caster, the
// difficulty class and the label.
func parseLastingInput(msg *playv1.AddLastingEffectRequest) (lastingInput, error) {
	var in lastingInput
	key, err := parseKey(msg.GetIdempotencyKey())
	if err != nil {
		return in, err
	}
	in.key = key
	if in.encounterID, err = parseCombatID(msg.GetEncounterId(), "encounter"); err != nil {
		return in, err
	}
	target := func(raw string) (string, error) { return parseCombatID(raw, "combatant") }
	if in.targetIDs, err = effectIDs(msg.GetTargetIds(), "target_ids", "combatant", target); err != nil {
		return in, err
	}
	if raw := msg.GetCasterId(); raw != "" {
		if in.casterID, err = parseCombatID(raw, "combatant"); err != nil {
			return in, err
		}
	}
	if dc := msg.SaveDc; dc != nil && (*dc < minEffectDC || *dc > maxEffectDC) {
		return in, errInvalidEffect("save_dc must be 1 to 40")
	}
	return in, checkEffectLabel(msg.GetPlayerLabel())
}

// effectIDs reads who an effect goes on, from the request's field: one to ten, none twice. read reads one ID and refuses it.
func effectIDs(raw []string, field, one string, read func(string) (string, error)) ([]string, error) {
	if n := len(raw); n < 1 || n > maxEffectTargets {
		return nil, errInvalidEffect(field + " must have 1 to 10 " + one + "s")
	}
	var ids []string
	for _, r := range raw {
		id, err := read(r)
		if err != nil {
			return nil, err
		}
		if slices.Contains(ids, id) {
			return nil, errInvalidEffect(field + " repeats a " + one)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// AddLastingEffect implements playv1connect.LastingEffectServiceHandler.
func (s *Service) AddLastingEffect(
	ctx context.Context,
	req *connect.Request[playv1.AddLastingEffectRequest],
) (*connect.Response[playv1.AddLastingEffectResponse], error) {
	m, err := authz.RequireCampaignRole(ctx, req.Msg.GetCampaignId(), authz.RoleMaster)
	if err != nil {
		return nil, err
	}
	in, err := parseLastingInput(req.Msg)
	if err != nil {
		return nil, err
	}
	var made []playdb.CombatantState
	var secret bool
	res, err := s.write(ctx, combatWrite{m: m, key: in.key, hash: idem.Hash(req.Msg), kind: eventLastingAdded, encounterID: in.encounterID}, func(c *combatTx) (any, error) {
		made = nil
		rows, ev, err := s.addLastingEffectTx(ctx, c, m, in, req.Msg)
		if err != nil {
			return nil, err
		}
		made, secret = rows, ev.Secret
		return ev, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "add an effect", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !secret)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.AddLastingEffectResponse{Encounter: out, Effects: s.addedCards(ctx, m, res, addedIDs(res, made))}), nil
}

// addLastingEffectTx is the change AddLastingEffect makes inside the combat's transaction: read
// and validate (the combat, the combatants), resolve the effect, write it and the concentration,
// and answer the effect it made and the event that tells it.
func (s *Service) addLastingEffectTx(ctx context.Context, c *combatTx, m authz.Membership, in lastingInput, msg *playv1.AddLastingEffectRequest) ([]playdb.CombatantState, actionEvent, error) {
	var none actionEvent
	if err := notEnded(c.enc); err != nil {
		return nil, none, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, none, err
	}
	targets, caster, err := lastingPartiesOf(cs, in, viewerOf(m))
	if err != nil {
		return nil, none, err
	}
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return nil, none, err
	}
	spec, opts, err := s.planLastingEffect(ctx, c, content, cs, msg, targets, caster)
	if err != nil {
		return nil, none, err
	}
	if err := s.holdConcentration(ctx, c, spec); err != nil {
		return nil, none, err
	}
	rows, err := s.putLastingEffects(ctx, c, cs, spec, opts)
	if err != nil {
		return nil, none, err
	}
	ev := addedPayload(c, rows, spec.key)
	c.characterID = &targets[0].CharacterID
	if err := touch(ctx, c); err != nil {
		return nil, none, err
	}
	return rows, ev, nil
}

// lastingPartiesOf finds the targets and the caster among the combatants, as the viewer sees them.
func lastingPartiesOf(cs []playdb.Combatant, in lastingInput, v combatViewer) ([]playdb.Combatant, *playdb.Combatant, error) {
	var targets []playdb.Combatant
	for _, id := range in.targetIDs {
		t, err := findCombatant(cs, id, v)
		if err != nil {
			return nil, nil, err
		}
		targets = append(targets, t)
	}
	if in.casterID == "" {
		return targets, nil, nil
	}
	cb, err := findCombatant(cs, in.casterID, v)
	if err != nil {
		return nil, nil, err
	}
	return targets, &cb, nil
}

// lastingSource is what the catalog says about an effect: how long it lasts when the master says
// nothing, and what the cast decided about its modifiers.
type lastingSource struct {
	fallback durationSpec
	opts     castOpts
}

// planLastingEffect resolves the request into the spec of the effect: the catalog entry, the
// duration, the concentration, who reads it and the label.
func (s *Service) planLastingEffect(ctx context.Context, c *combatTx, content *rules.Content, cs []playdb.Combatant, msg *playv1.AddLastingEffectRequest, targets []playdb.Combatant, caster *playdb.Combatant) (effectSpec, castOpts, error) {
	catalogKey := msg.GetCatalogKey()
	spec := effectSpec{key: catalogKey, caster: caster, targets: targets, dc: msg.SaveDc, audience: ""}
	var src lastingSource
	var err error
	switch catalogKindOf(catalogKey) {
	case catalogCondition:
		src, err = lastingConditionSource(content, &spec)
	case catalogSpell:
		src, err = s.lastingSpellSource(ctx, c, content, &spec, msg.GetAbilityKey())
	default:
		src, err = lastingMasterSource(content, &spec)
	}
	if err != nil {
		return spec, src.opts, err
	}
	err = applyLastingChoices(&spec, cs, msg, src.fallback)
	return spec, src.opts, err
}

// lastingConditionSource is a condition: until dismissed, read as the condition says.
func lastingConditionSource(content *rules.Content, spec *effectSpec) (lastingSource, error) {
	info, err := conditionOfCatalog(content, spec.key)
	if err != nil {
		return lastingSource{}, err
	}
	spec.sourceKind, spec.conditions = "master", []string{spec.key}
	spec.audience = info.Visibility
	return lastingSource{fallback: durationSpec{Kind: rules.EffectDurationUntilDismissed}}, nil
}

// lastingSpellSource is a spell's effect: its modifiers worked out from the caster, and the spell's
// own duration.
func (s *Service) lastingSpellSource(ctx context.Context, c *combatTx, content *rules.Content, spec *effectSpec, abilityKey string) (lastingSource, error) {
	src := lastingSource{fallback: durationSpec{Kind: rules.EffectDurationUntilDismissed}}
	def, err := spellEffectOfCatalog(content, spec.key)
	if err != nil {
		return src, err
	}
	spec.sourceKind, spec.def, spec.concentration = "spell", def, def.Concentration && spec.caster != nil
	ability, err := s.abilityChoiceOf(ctx, c, spec.key, abilityKey)
	if err != nil {
		return src, err
	}
	casterCharacter := ""
	if spec.caster != nil {
		casterCharacter = spec.caster.CharacterID
	}
	if src.opts, err = s.castOptsOf(ctx, c, def, ability, casterCharacter); err != nil {
		return src, err
	}
	if spec.modifiers, _, err = s.modifiersFor(ctx, c, def, "", src.opts); err != nil {
		return src, err
	}
	if r := content.SpellEffectRounds(spec.key); r > 0 {
		src.fallback = durationSpec{Kind: rules.EffectDurationRounds, Rounds: int32(r)} //nolint:gosec // 10 rounds a minute
	} else if def.Concentration {
		src.fallback = durationSpec{Kind: rules.EffectDurationConcentration}
	}
	return src, nil
}

// lastingMasterSource is an effect of the master's own, with the duration the catalog gives it.
func lastingMasterSource(content *rules.Content, spec *effectSpec) (lastingSource, error) {
	def, err := masterEffectOfCatalog(content, spec.key)
	if err != nil {
		return lastingSource{}, err
	}
	spec.sourceKind, spec.def = "master", def
	return lastingSource{fallback: durationSpec{Kind: def.Duration.Kind, Rounds: int32(def.Duration.Rounds)}}, nil //nolint:gosec // a small number of the file
}

// applyLastingChoices puts what the master chose on the spec: the duration (checked against the
// combatants), the concentration, who sees the effect and the label.
func applyLastingChoices(spec *effectSpec, cs []playdb.Combatant, msg *playv1.AddLastingEffectRequest, fallback durationSpec) error {
	var err error
	if spec.dur, err = lastingDurationOf(msg.GetDuration(), fallback); err != nil {
		return err
	}
	if spec.dur.Anchor != "" && !slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return o.ID == spec.dur.Anchor }) {
		return errCombatantNotFound()
	}
	if msg.Concentration != nil && spec.caster != nil && spec.def != nil && spec.sourceKind == "spell" {
		spec.concentration = msg.GetConcentration()
	}
	if v := msg.PlayerVisible; v != nil {
		spec.visible = v
	}
	spec.audience = effecttext.ChosenAudience(msg.GetAudience(), spec.audience)
	spec.label = msg.GetPlayerLabel()
	return nil
}

// holdConcentration makes the effect the caster's concentration. One concentration for each
// caster: the new spell ends the old one and what it held.
func (s *Service) holdConcentration(ctx context.Context, c *combatTx, spec effectSpec) error {
	caster := spec.caster
	if !spec.concentration || caster == nil {
		return nil
	}
	if caster.ConcentrationSpell != nil && *caster.ConcentrationSpell != spec.key {
		if err := s.loseConcentration(ctx, c, *caster); err != nil {
			return err
		}
	}
	if err := c.q.SetCombatantConcentration(ctx, playdb.SetCombatantConcentrationParams{ID: caster.ID, ConcentrationSpell: &spec.key}); err != nil {
		return fmt.Errorf("set the concentration: %w", err)
	}
	return nil
}

// putLastingEffects writes the effect on the targets. An effect that sets a base armor class is a
// record for each target, with the class worked out for it, and none for a target that wears armor;
// when it takes no hold of any, the master is told.
func (s *Service) putLastingEffects(ctx context.Context, c *combatTx, cs []playdb.Combatant, spec effectSpec, opts castOpts) ([]playdb.CombatantState, error) {
	if !hasBaseAC(spec.def) {
		return s.addEffects(ctx, c, cs, spec)
	}
	// The base armor class is the target's own (13 + its Dexterity).
	var rows []playdb.CombatantState
	spec.group = uuid.New().String()
	for _, t := range spec.targets {
		mods, ok, err := s.modifiersForTarget(ctx, c, spec.def, t, opts)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		one := spec
		one.targets, one.modifiers = []playdb.Combatant{t}, mods
		made, err := s.addEffects(ctx, c, cs, one)
		if err != nil {
			return nil, err
		}
		rows = append(rows, made...)
	}
	if len(rows) == 0 {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the effect takes no hold of these targets"))
	}
	return rows, nil
}

// addedIDs are the ids of the effect rows an AddLastingEffect call answers for: the ones it made,
// or, for a retry that made nothing, the ones its first answer named in the event it wrote.
func addedIDs(res combatResult, made []playdb.CombatantState) []string {
	if !res.repeated {
		var ids []string
		for _, st := range made {
			ids = append(ids, st.ID)
		}
		return ids
	}
	ev, err := readEvent(res.payload)
	if err != nil || ev.Lasting == nil {
		return nil
	}
	return ev.Lasting.Effects
}

// addedCards are the cards of the effects the call answers for (their row ids), as the master
// reads them; read after the commit, and none when the read fails or there are none.
func (s *Service) addedCards(ctx context.Context, m authz.Membership, res combatResult, made []string) []*playv1.LastingEffect {
	if len(made) == 0 {
		return nil
	}
	d, err := s.encounterDataOf(ctx, res)
	if err != nil {
		return nil
	}
	ev, err := s.effectViewerFor(ctx, m, d, combatViewer{master: true}, s.namesFor(ctx, m.CampaignID))
	if err != nil {
		return nil
	}
	var cards []*playv1.LastingEffect
	for _, g := range groupsOf(d.states) {
		if slices.ContainsFunc(g.rows, func(st playdb.CombatantState) bool {
			return slices.Contains(made, st.ID)
		}) {
			cards = append(cards, ev.card(g, ""))
		}
	}
	return cards
}

// addedPayload is the event of a casting of an effect that began: one line for it.
func addedPayload(c *combatTx, rows []playdb.CombatantState, key string) actionEvent {
	var targets, ids []string
	for _, st := range rows {
		targets, ids = append(targets, st.CombatantID), append(ids, st.ID)
	}
	ev := actionEvent{Round: c.enc.Round}
	if len(rows) == 0 {
		return ev
	}
	first := rows[0]
	var rounds int32
	if first.EndsRound != nil {
		rounds = max(*first.EndsRound-max(c.enc.Round, 1), 0)
	}
	ev.Actor, ev.Target = conv.OrZero(first.SourceID), targets[0]
	ev.Secret = !first.PlayerVisible || first.Audience != audienceAll
	ev.Lasting = &lastingEvent{Key: key, Change: "added", Targets: targets, Caster: conv.OrZero(first.SourceID), Rounds: rounds, Effects: ids}
	return ev
}
