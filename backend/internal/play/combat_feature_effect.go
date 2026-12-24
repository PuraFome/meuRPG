package play

import (
	"context"
	"fmt"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/effectmods"
	"github.com/PuraFome/meuRPG/backend/internal/play/effecttext"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/riders"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The lasting effect a feature offers on a hit (#869). The rider names it in EffectKey, a key of its own that is the
// row's source; the row's group is the offer's ID, which the undo of the answer finds it by. It is put by the way of a
// spell's effect (putLastingOnTargets).

// featureEffectOf is the definition of the effect the rider leaves.
func (s *Service) featureEffectOf(ctx context.Context, c *combatTx, r link.HitRider) (*rules.Content, *rules.EffectDef, error) {
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	def, ok := content.CombatEffect(r.EffectKey)
	if !ok {
		return nil, nil, errRiderOver()
	}
	return content, def, nil
}

// featureAgainst are the conditions of the rider's effect, which some creatures save against with advantage (none for
// a push or a pull). It keeps on the line of the answer who reads it: as far as the effect's own lines go (RN-10).
func (s *Service) featureAgainst(ctx context.Context, c *combatTx, r link.HitRider, target playdb.Combatant, re *riderEvent) ([]string, error) {
	if r.EffectKey == "" {
		return nil, nil
	}
	_, def, err := s.featureEffectOf(ctx, c, r)
	if err != nil {
		return nil, err
	}
	visible, audience := effectSpec{def: def}.visibilityOf()
	if !visible || audience != audienceAll {
		re.OwnersOnly = true
		re.EffectHidden = s.effectHiddenFrom(playdb.CombatantState{PlayerVisible: visible, Audience: audience}, []playdb.Combatant{target})
	}
	return def.Conditions, nil
}

// applyFeatureEffect puts the effect on a target that did not resist it. A target a ward keeps a condition from gets no
// row, and the line says so (kept_off). An immune target of a rider with a saving throw reads as one that passed; with
// none the effect goes on and gives nothing. Either way only the master reads why.
func (s *Service) applyFeatureEffect(ctx context.Context, c *combatTx, cs []playdb.Combatant, row playdb.HitRider, attacker, target playdb.Combatant, r link.HitRider, re *riderEvent) error {
	content, def, err := s.featureEffectOf(ctx, c, r)
	if err != nil {
		return err
	}
	targs := []playdb.Combatant{target}
	report := func() actionEvent {
		return actionEvent{CastID: row.ID, Hits: []castHit{{Target: target.ID, Outcome: outcomeHit}}}
	}
	probe := report()
	taken, err := s.spellHolds(ctx, c, content, def, "", attacker, targs, &probe)
	if err != nil {
		return err
	}
	if len(taken) == 0 {
		re.NoEffectWhy = probe.Hits[0].NoEffectWhy
		if re.NoEffectWhy == whyWarded {
			re.KeptOff = keptOffCondition(def.Conditions) // no row: nothing is told as if it held
			return nil
		}
		if r.SaveAbility != "" {
			re.Result = riderSaved
			return nil
		}
		def = givingNothing(def)
	}
	made := report()
	sp := link.Spell{Key: r.EffectKey, CasterDC: r.SaveDC}
	if _, err := s.putLastingOnTargets(ctx, c, cs, sp, 0, attacker, targs, "", def, &made); err != nil {
		return err
	}
	if h := made.Hits[0]; h.Restore != nil {
		re.Hit = &h // the temporary hit points the effect gave, for the undo
	}
	return nil
}

// keptOffCondition is the condition of a ward's refusal that says who reads it: one with an outward sign when the
// effect has one. A ward refuses only an effect that names a condition.
func keptOffCondition(conditions []string) string {
	if seen := withoutOwnerOnly(slices.Clone(conditions)); len(seen) > 0 {
		return seen[0]
	}
	return conditions[0]
}

// givingNothing is the effect on a target it takes no hold of: a row with nothing in force (feature_effect_told.go).
func givingNothing(def *rules.EffectDef) *rules.EffectDef {
	d := *def
	d.Conditions, d.Modifiers, d.EndSave, d.StartSave, d.Trigger = nil, effectmods.Inert(def.Conditions), nil, nil, nil
	return &d
}

// asFeature makes the row of a feature's effect: the feature is its source, and a second one replaces it (the same
// feature's effects never add up).
func (spec *effectSpec) asFeature() {
	if spec.def.Kind == riders.Feature {
		spec.sourceKind, spec.replaces = riders.Feature, true
	}
}

// featureTexts is the sentence of an offer's effect, as each viewer reads it. The content is read for the first one:
// a view with no effect on offer reads none.
func (s *Service) featureTexts(ctx context.Context, m authz.Membership) func(combatViewer, link.HitRider, playdb.Combatant, playdb.Combatant) string {
	var content *rules.Content
	var names func(string) string
	return func(v combatViewer, r link.HitRider, attacker, target playdb.Combatant) string {
		if content == nil {
			read, err := s.roster.RulesContent(ctx, nil, m.CampaignID)
			if err != nil {
				s.logger.WarnContext(ctx, "play: cannot read the rules content", "error", err)
				return ""
			}
			content, names = read, s.namesFor(ctx, m.CampaignID)
		}
		def, ok := content.CombatEffect(r.EffectKey)
		if !ok {
			return ""
		}
		return effecttext.Sentence(def, effecttext.Reading{Feature: r.NamePT, Target: target.Label, Attacker: attacker.Label, Own: v.owns(attacker)}, names)
	}
}

// offerText writes on an APPLY offer what the effect does.
func (d *encounterData) offerText(o *playv1.HitRiderOffer, v combatViewer, r link.HitRider, attacker, target playdb.Combatant) *playv1.HitRiderOffer {
	if r.EffectKey != "" && d.featureText != nil {
		o.EffectTextPt = d.featureText(v, r, attacker, target)
	}
	return o
}

// featureEffectBack takes away the effect an answer put, by the offer's ID, and what it gave at once. The row it
// replaced is back already (effectsBack).
func (u *undoer) featureEffectBack(ctx context.Context, r *riderEvent) error {
	rows, err := u.c.q.ListLastingEffects(ctx, u.c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	var who []string
	for _, st := range rows {
		if conv.OrZero(st.GroupID) != r.RiderID || conv.OrZero(st.SourceKind) != riders.Feature {
			continue
		}
		if err := u.c.q.DeleteLastingEffect(ctx, st.ID); err != nil {
			return fmt.Errorf("take the effect back: %w", err)
		}
		who = append(who, st.CombatantID)
	}
	if len(who) > 0 {
		if err := u.s.refreshCombatants(ctx, u.c, who...); err != nil {
			return err
		}
	}
	if r.Hit == nil {
		return nil
	}
	return u.castHitTargetBack(ctx, *r.Hit)
}
