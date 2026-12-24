package play

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/effecttext"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The master's calls on the effects that last (RN-22): "Adicionar efeito", "Mudar a duração", "Os
// jogadores veem este efeito", "Encerrar" and "Tirar de um alvo". The table they act on is read in
// lasting_effects_table.go. Every call is the master's (a player gets not_found for anything of it,
// RN-10) and every write takes an idempotency key.

// The limits of what the master writes.
const (
	maxEffectTargets = 10
	maxEffectRounds  = 600
	maxEffectLabel   = 30
	// looseConditionPrefix is the id of a condition the master marked by hand, which the table lists
	// as an effect with no origin and no end: "condition:<combatant id>:<condition key>".
	looseConditionPrefix = "loose:"
)

// lastingDurationOf reads the duration the master picked.
func lastingDurationOf(ch *playv1.EffectDurationChoice, fallback durationSpec) (durationSpec, error) {
	if ch == nil || ch.GetKind() == playv1.EffectDurationKind_EFFECT_DURATION_KIND_UNSPECIFIED {
		return fallback, nil
	}
	d := durationSpec{Kind: effecttext.DurationKindOf(ch.GetKind()), Rounds: ch.GetRounds()}
	if raw := ch.GetAnchorCombatantId(); raw != "" {
		id, err := parseCombatID(raw, "combatant")
		if err != nil {
			return d, err
		}
		d.Anchor = id
	}
	bad := func(text string) error { return connect.NewError(connect.CodeInvalidArgument, errors.New(text)) }
	switch d.Kind {
	case rules.EffectDurationRounds:
		if d.Rounds < 1 || d.Rounds > maxEffectRounds {
			return d, bad("duration.rounds must be 1 to 600")
		}
	case rules.EffectDurationUntilStartOfTurnOf, rules.EffectDurationUntilEndOfTurnOf:
		if d.Anchor == "" {
			return d, bad("duration.anchor_combatant_id is the combatant whose turn ends it")
		}
		d.Rounds = 0
	default:
		d.Rounds, d.Anchor = 0, ""
	}
	return d, nil
}

// encounterDataOf reads the combat a change was about, after the commit.
func (s *Service) encounterDataOf(ctx context.Context, res combatResult) (*encounterData, error) {
	pctx, stop := afterCommit(ctx)
	defer stop()
	enc, err := s.queries.GetEncounterInSession(pctx, playdb.GetEncounterInSessionParams{GameSessionID: res.session.ID, ID: res.encounterID})
	if err != nil {
		return nil, err
	}
	return loadEncounter(pctx, s.queries, enc, s.d20Rerolls)
}

// groupRowsOf are the rows of the casting an effect id belongs to: every target of it. A row that
// is not in the combat is not found, the same for one that never was.
func groupRowsOf(rows []playdb.CombatantState, id string) ([]playdb.CombatantState, error) {
	i := slices.IndexFunc(rows, func(st playdb.CombatantState) bool { return st.ID == id })
	if i < 0 {
		return nil, errEffectNotFound()
	}
	f := rows[i]
	return slices.DeleteFunc(slices.Clone(rows), func(st playdb.CombatantState) bool {
		return conv.OrZero(st.GroupID) != conv.OrZero(f.GroupID) || conv.OrZero(st.SourceKey) != conv.OrZero(f.SourceKey)
	}), nil
}

// effectCall is what the master's calls on one running effect read before the transaction: the
// campaign's master, the key, the combat and the effect.
type effectCall struct {
	m     authz.Membership
	key   string
	encID string
	effID string
}

// readEffectCall checks who calls and reads the key, the combat and the effect, in this order.
func readEffectCall(ctx context.Context, campaignID, rawKey, rawEncounter, rawEffect string) (effectCall, error) {
	var call effectCall
	m, key, encID, err := masterCall(ctx, campaignID, rawKey, rawEncounter)
	call.m = m
	if err != nil {
		return call, err
	}
	call.key, call.encID = key, encID
	if call.effID, err = parseCombatID(rawEffect, "effect"); err != nil {
		return call, errEffectNotFound()
	}
	return call, nil
}

// loadEffectGroup reads the rows of the casting an effect id belongs to.
func loadEffectGroup(ctx context.Context, c *combatTx, effID string) ([]playdb.CombatantState, error) {
	all, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return nil, fmt.Errorf("list the effects: %w", err)
	}
	return groupRowsOf(all, effID)
}

// roundsLeftOf are the rounds from the one that runs to the end of a row, none for one with no end.
func roundsLeftOf(enc playdb.Encounter, endsRound *int32) int32 {
	if endsRound == nil {
		return 0
	}
	return max(*endsRound-max(enc.Round, 1), 0)
}

// ChangeLastingEffectDuration implements playv1connect.LastingEffectServiceHandler.
func (s *Service) ChangeLastingEffectDuration(
	ctx context.Context,
	req *connect.Request[playv1.ChangeLastingEffectDurationRequest],
) (*connect.Response[playv1.ChangeLastingEffectDurationResponse], error) {
	call, err := readEffectCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId(), req.Msg.GetEffectId())
	if err != nil {
		return nil, err
	}
	m := call.m
	var secret bool
	res, err := s.write(ctx, combatWrite{m: m, key: call.key, hash: idem.Hash(req.Msg), kind: eventLastingChanged, encounterID: call.encID}, func(c *combatTx) (any, error) {
		ev, err := s.changeDurationTx(ctx, c, call.effID, req.Msg.GetDuration())
		if err != nil {
			return nil, err
		}
		secret = ev.Secret
		return ev, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "change an effect's duration", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !secret)
	})
	if err != nil {
		return nil, err
	}
	resp := &playv1.ChangeLastingEffectDurationResponse{Encounter: out}
	resp.Effect = s.cardAfter(ctx, m, res, call.effID)
	return connect.NewResponse(resp), nil
}

// changeDurationTx is the change ChangeLastingEffectDuration makes inside the combat's
// transaction: read the casting and the combatants, work out the new end of each target, write it
// and answer the event.
func (s *Service) changeDurationTx(ctx context.Context, c *combatTx, effID string, choice *playv1.EffectDurationChoice) (actionEvent, error) {
	var none actionEvent
	if err := notEnded(c.enc); err != nil {
		return none, err
	}
	rows, err := loadEffectGroup(ctx, c, effID)
	if err != nil {
		return none, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return none, err
	}
	var caster *playdb.Combatant
	if i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == conv.OrZero(rows[0].SourceID) }); i >= 0 {
		caster = &cs[i]
	}
	dur, err := lastingDurationOf(choice, durationSpec{Kind: conv.OrZero(rows[0].DurationKind)})
	if err != nil {
		return none, err
	}
	if dur.Anchor != "" && !slices.ContainsFunc(cs, func(o playdb.Combatant) bool { return o.ID == dur.Anchor }) {
		return none, errCombatantNotFound()
	}
	changed, targets, err := s.writeNewEnds(ctx, c, cs, rows, dur, caster)
	if err != nil {
		return none, err
	}
	first := changed[0]
	secret := s.effectHiddenFrom(first, targetsOf(cs, targets))
	rounds := roundsLeftOf(c.enc, first.EndsRound)
	c.characterID = &cs[0].CharacterID
	if err := touch(ctx, c); err != nil {
		return none, err
	}
	return actionEvent{
		Round: c.enc.Round, Secret: secret, Actor: conv.OrZero(first.SourceID), Target: targets[0],
		Lasting: &lastingEvent{Key: conv.OrZero(first.SourceKey), Change: "duration", Targets: targets, Rounds: rounds, Effects: []string{first.ID}},
	}, nil
}

// writeNewEnds writes the end the duration gives each row of a casting, and answers the rows
// written and the combatants they are on.
func (s *Service) writeNewEnds(ctx context.Context, c *combatTx, cs []playdb.Combatant, rows []playdb.CombatantState, dur durationSpec, caster *playdb.Combatant) ([]playdb.CombatantState, []string, error) {
	var changed []playdb.CombatantState
	var targets []string
	for _, st := range rows {
		i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == st.CombatantID })
		if i < 0 {
			continue
		}
		round, who, phase := endsOf(c.enc, cs, dur, caster, cs[i])
		row, err := c.q.SetLastingEffectEnds(ctx, playdb.SetLastingEffectEndsParams{ID: st.ID, DurationKind: &dur.Kind, EndsRound: round, EndsCombatantID: who, EndsPhase: phase})
		if err != nil {
			return nil, nil, fmt.Errorf("change the duration: %w", err)
		}
		changed = append(changed, row)
		targets = append(targets, st.CombatantID)
	}
	return changed, targets, nil
}

// cardAfter reads the effect a change was about, as the master reads it now; nil when it is gone.
func (s *Service) cardAfter(ctx context.Context, m authz.Membership, res combatResult, id string) *playv1.LastingEffect {
	d, err := s.encounterDataOf(ctx, res)
	if err != nil {
		return nil
	}
	ev, err := s.effectViewerFor(ctx, m, d, combatViewer{master: true}, s.namesFor(ctx, m.CampaignID))
	if err != nil {
		return nil
	}
	for _, g := range groupsOf(d.states) {
		if slices.ContainsFunc(g.rows, func(st playdb.CombatantState) bool { return st.ID == id }) {
			return ev.card(g, "")
		}
	}
	return nil
}

// visibilityInput is what SetLastingEffectVisibility reads of the master's choice: the label
// (trimmed, none when empty) and who reads the effect.
type visibilityInput struct {
	label    string
	audience string
}

// readVisibilityInput checks the label and reads the audience.
func readVisibilityInput(msg *playv1.SetLastingEffectVisibilityRequest) (visibilityInput, error) {
	in := visibilityInput{label: strings.TrimSpace(msg.GetPlayerLabel()), audience: audienceAll}
	if utf8.RuneCountInString(in.label) > maxEffectLabel {
		return in, connect.NewError(connect.CodeInvalidArgument, errors.New("player_label must have at most 30 characters"))
	}
	switch msg.GetAudience() {
	case playv1.EffectAudience_EFFECT_AUDIENCE_UNSPECIFIED, playv1.EffectAudience_EFFECT_AUDIENCE_ALL:
	case playv1.EffectAudience_EFFECT_AUDIENCE_OWNER:
		in.audience = audienceOwner
	default: // a value the server does not know: the master's alone
		in.audience = audienceMaster
	}
	return in, nil
}

// SetLastingEffectVisibility implements playv1connect.LastingEffectServiceHandler.
func (s *Service) SetLastingEffectVisibility(
	ctx context.Context,
	req *connect.Request[playv1.SetLastingEffectVisibilityRequest],
) (*connect.Response[playv1.SetLastingEffectVisibilityResponse], error) {
	call, err := readEffectCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId(), req.Msg.GetEffectId())
	if err != nil {
		return nil, err
	}
	m := call.m
	in, err := readVisibilityInput(req.Msg)
	if err != nil {
		return nil, err
	}
	res, err := s.write(ctx, combatWrite{m: m, key: call.key, hash: idem.Hash(req.Msg), kind: eventLastingVisibility, encounterID: call.encID}, func(c *combatTx) (any, error) {
		return s.setVisibilityTx(ctx, c, call.effID, in, req.Msg.GetPlayerVisible())
	})
	if err != nil {
		return nil, s.dbError(ctx, "set an effect's visibility", err)
	}
	out, err := s.finish(ctx, m, res, s.changed(m.CampaignID))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.SetLastingEffectVisibilityResponse{Encounter: out, Effect: s.cardAfter(ctx, m, res, call.effID)}), nil
}

// setVisibilityTx is the change SetLastingEffectVisibility makes inside the combat's transaction:
// every row of the casting takes the switch, and one line for the master alone tells it.
func (s *Service) setVisibilityTx(ctx context.Context, c *combatTx, effID string, in visibilityInput, visible bool) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	rows, err := loadEffectGroup(ctx, c, effID)
	if err != nil {
		return nil, err
	}
	var lbl *string
	if in.label != "" {
		lbl = &in.label
	}
	masterOnly, stored := effecttext.StoredAudience(in.audience)
	for _, st := range rows {
		if _, err := c.q.SetLastingEffectVisibility(ctx, playdb.SetLastingEffectVisibilityParams{ID: st.ID, PlayerVisible: visible && !masterOnly, Audience: stored, PlayerLabel: lbl}); err != nil {
			return nil, fmt.Errorf("set the visibility: %w", err)
		}
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	// A line for the master alone: a switch is nothing the table reads.
	return actionEvent{
		Round: c.enc.Round, Secret: true, Actor: conv.OrZero(rows[0].SourceID), Target: rows[0].CombatantID,
		Lasting: &lastingEvent{Key: conv.OrZero(rows[0].SourceKey), Change: "visibility", Effects: []string{rows[0].ID}},
	}, nil
}
