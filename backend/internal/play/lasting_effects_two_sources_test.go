package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A condition with two sources (an effect and a mark of the master, a trap, a hold, a shove, a familiar's sight) ends
// with the last of them. These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	proneCondition     = "condition:prone"
	grappledCondition  = "condition:grappled"
	blindedCondition   = "condition:blinded"
	paralyzedCondition = "condition:paralyzed"
)

// ownOf is the conditions of the combatant that stand by themselves and that an effect gives too, as stored.
func (a *armed) ownOf(t *testing.T, e *playv1.Encounter, label string) []string {
	t.Helper()
	var own []string
	if err := a.h.pool.QueryRow(t.Context(), `SELECT own_conditions FROM combatants WHERE id = $1`, byLabel(t, a.get(t, a.master), label).GetId()).Scan(&own); err != nil {
		t.Fatalf("read own_conditions of %s in %s: %v", label, e.GetId(), err)
	}
	return own
}

// giveByEffect has the master add an effect that gives a condition, and returns its ID.
func (a *armed) giveByEffect(t *testing.T, e *playv1.Encounter, key, label string) string {
	t.Helper()
	return a.mustAddEffect(t, e, key, []string{label}, a.rounds(t, 10, label)).GetEffects()[0].GetId()
}

func (a *armed) endByID(t *testing.T, e *playv1.Encounter, id string) {
	t.Helper()
	if _, err := a.master.lasting.EndLastingEffect(t.Context(), connect.NewRequest(&playv1.EndLastingEffectRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), EffectId: id, Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
	})); err != nil {
		t.Fatalf("EndLastingEffect() error = %v", err)
	}
}

// markCard is the ID of the master's list's "Do mestre" card of the condition on the combatant, "" when there is none.
func (a *armed) markCard(t *testing.T, e *playv1.Encounter, label, key string) string {
	t.Helper()
	res, err := a.master.lasting.ListLastingEffects(t.Context(), connect.NewRequest(&playv1.ListLastingEffectsRequest{CampaignId: a.campaignID, EncounterId: e.GetId()}))
	if err != nil {
		t.Fatalf("ListLastingEffects() error = %v", err)
	}
	id := byLabel(t, a.get(t, a.master), label).GetId()
	for _, card := range res.Msg.GetEffects() {
		if card.GetOriginPt() == "Do mestre" && card.GetSourceKey() == key && slices.Contains(card.GetTargetIds(), id) && strings.HasPrefix(card.GetId(), looseConditionPrefix) {
			return card.GetId()
		}
	}
	return ""
}

func (a *armed) wantHas(t *testing.T, when, label, key string, want bool) {
	t.Helper()
	if got := hasCondition(a.get(t, a.master), t, label, key); got != want {
		t.Errorf("%s: %s has %s = %v, want %v", when, label, key, got, want)
	}
}

// The mark the master made and the spell's Invisibility: the attack ends the spell, the mark stays, and its own card.
// Taking the attack back brings both, and the end of the spell by its caster still leaves the mark.
func TestAMarkOutlivesTheInvisibilityAnAttackEnds(t *testing.T) {
	t.Parallel()
	a := newVeilers(t)
	e := a.castersFight(t, 1)
	a.setConditions(t, e, "Toren", veilCondition)
	a.veil(t, e, "Toren")
	e = a.passTo(t, e, "Toren")
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", func(r *playv1.RollAttackRequest) { r.D20Faces = []int32{2, 3} })
	a.wantHas(t, "after the attack", "Toren", veilCondition, true)
	if a.markCard(t, e, "Toren", veilCondition) == "" || cardOf(t, byLabel(t, a.get(t, a.master), "Toren"), veilKey) != nil {
		t.Error("after the attack: want the master's card and no card of the spell")
	}
	a.undoLast(t, e)
	if own := a.ownOf(t, e, "Toren"); !slices.Equal(own, []string{veilCondition}) {
		t.Errorf("after the undo own_conditions = %v, want the mark", own)
	}
	a.dropVeil(t, e)
	a.wantHas(t, "after the concentration ended", "Toren", veilCondition, true)
}

// The master's card of a condition an effect gives too takes the mark alone: the effect's stays until it ends.
func TestEndingTheMastersCardLeavesTheEffectsCondition(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.setConditions(t, e, "Goblin", restrainedCondition)
	effect := a.giveByEffect(t, e, restrainedCondition, "Goblin")
	card := a.markCard(t, e, "Goblin", restrainedCondition)
	if card == "" {
		t.Fatal("the master reads no card of his mark beside the effect's")
	}
	a.endByID(t, e, card)
	a.wantHas(t, "after the card", "Goblin", restrainedCondition, true)
	if got := a.ownOf(t, e, "Goblin"); len(got) != 0 || a.markCard(t, e, "Goblin", restrainedCondition) != "" {
		t.Errorf("after the card: own_conditions = %v, want no mark left", got)
	}
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", restrainedCondition, false)
}

// Marking what an effect already gives changes nothing: no mark of its own and no line.
func TestMarkingWhatAnEffectGivesChangesNothing(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	effect := a.giveByEffect(t, e, restrainedCondition, "Goblin")
	lines := asJSON(t, a.log(t, a.master, e))
	a.setConditions(t, e, "Goblin", restrainedCondition)
	if got := a.ownOf(t, e, "Goblin"); len(got) != 0 {
		t.Errorf("own_conditions = %v, want none", got)
	}
	if after := asJSON(t, a.log(t, a.master, e)); after != lines {
		t.Errorf("the log changed: %s", after)
	}
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", restrainedCondition, false)
}

// The end of an effect whose condition stays writes the effect's line and no line of the condition.
func TestEndingTheEffectOfAStandingConditionSaysNothingOfTheCondition(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.setConditions(t, e, "Goblin", restrainedCondition)
	effect := a.giveByEffect(t, e, restrainedCondition, "Goblin")
	before := entryIDs(a.log(t, a.master, e))
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", restrainedCondition, true)
	var kinds []playv1.CombatLogKind
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, line := range r.GetEntries() {
			if !slices.Contains(before, line.GetId()) {
				kinds = append(kinds, line.GetKind())
			}
		}
	}
	other := func(k playv1.CombatLogKind) bool { return k != playv1.CombatLogKind_COMBAT_LOG_KIND_EFFECT }
	if len(kinds) == 0 || slices.ContainsFunc(kinds, other) {
		t.Errorf("the lines of the end = %v, want the effect's alone", kinds)
	}
}

// entryIDs are the IDs of the lines of the log.
func entryIDs(log *playv1.ListCombatLogResponse) []string {
	var ids []string
	for _, r := range log.GetRounds() {
		for _, line := range r.GetEntries() {
			ids = append(ids, line.GetId())
		}
	}
	return ids
}

// A shove and a grapple over an effect's condition are sources of their own.
func TestAShoveOrAGrappleOutlivesTheEffectThatGaveTheSameCondition(t *testing.T) {
	t.Parallel()
	t.Run("shove", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		c := a.arena(t, arenaPlan{})
		effect := a.giveByEffect(t, c.e, proneCondition, c.hob)
		started := c.mustStart(t, a.caio, func(r *playv1.StartContestRequest) {
			c.h.roller.queue(18)
			r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Toren"), c.id(t, c.hob), playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
		})
		c.mustRespond(t, a.master, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2)
		c.mustShove(t, a.caio, started.GetContest().GetId(), playv1.ShoveOutcome_SHOVE_OUTCOME_PRONE)
		a.endByID(t, c.e, effect)
		a.wantHas(t, "after the effect", c.hob, proneCondition, true)
	})
	t.Run("grapple", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		c := a.arena(t, arenaPlan{})
		effect := a.giveByEffect(t, c.e, grappledCondition, c.hob)
		c.grappleWon(t)
		a.endByID(t, c.e, effect)
		a.wantHas(t, "after the effect", c.hob, grappledCondition, true)
	})
	t.Run("the grapple ends first", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		c := a.arena(t, arenaPlan{})
		effect := a.giveByEffect(t, c.e, grappledCondition, c.hob)
		c.grappleWon(t)
		if _, err := c.releaseWith(t, a.caio, func(r *playv1.ReleaseGrappleRequest) { r.GrappledId = c.id(t, c.hob) }); err != nil {
			t.Fatalf("ReleaseGrapple() error = %v", err)
		}
		a.wantHas(t, "after the release", c.hob, grappledCondition, true)
		a.endByID(t, c.e, effect)
		a.wantHas(t, "after the effect", c.hob, grappledCondition, false)
	})
}

// A trap over an effect's condition is a source of its own, and its undo takes that source away.
func TestATrapOutlivesTheEffectThatGaveTheSameCondition(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	e := r.fight(t)
	effect := r.giveByEffect(t, e, proneCondition, "Toren")
	p := r.trap(t, "Fosso", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: proneCondition}}}
	})
	fire := func() {
		t.Helper()
		if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{r.id(t, "Toren")} }); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
	}
	fire()
	r.undoLast(t)
	if got := r.ownOf(t, e, "Toren"); len(got) != 0 {
		t.Errorf("after the undo own_conditions = %v, want none", got)
	}
	p = r.trap(t, "Alçapão", 21, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: proneCondition}}}
	})
	fire()
	r.endByID(t, e, effect)
	r.wantHas(t, "after the effect", "Toren", proneCondition, true)
}

// A familiar's sight over an effect's Blinded is a source of its own: it outlives the effect, its stop takes only
// itself, and the undo of its start gives the effect's alone back.
func TestAFamiliarsSightAndAnEffectThatBlindsEndEachAlone(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (*shapers, *playv1.Encounter, string) {
		t.Helper()
		s := newShapers(t)
		s.nanquim(t)
		e := s.pensantusFirst(t, nil)
		effect := s.giveByEffect(t, e, blindedCondition, "Pensantus")
		return s, e, effect
	}
	t.Run("the effect ends first", func(t *testing.T) {
		t.Parallel()
		s, e, effect := setup(t)
		s.mustSight(t, s.ana, s.pens, true)
		s.endByID(t, e, effect)
		s.wantHas(t, "after the effect", "Pensantus", blindedCondition, true)
		s.mustSight(t, s.ana, s.pens, false)
		s.wantHas(t, "after the stop", "Pensantus", blindedCondition, false)
	})
	t.Run("the sight ends first", func(t *testing.T) {
		t.Parallel()
		s, e, effect := setup(t)
		s.mustSight(t, s.ana, s.pens, true)
		s.mustSight(t, s.ana, s.pens, false)
		s.wantHas(t, "after the stop", "Pensantus", blindedCondition, true)
		s.endByID(t, e, effect)
		s.wantHas(t, "after the effect", "Pensantus", blindedCondition, false)
	})
	t.Run("the start is taken back", func(t *testing.T) {
		t.Parallel()
		s, e, effect := setup(t)
		s.mustSight(t, s.ana, s.pens, true)
		s.undoLast(t, e)
		if got := s.ownOf(t, e, "Pensantus"); len(got) != 0 {
			t.Errorf("after the undo own_conditions = %v, want none", got)
		}
		s.endByID(t, e, effect)
		s.wantHas(t, "after the effect", "Pensantus", blindedCondition, false)
	})
}

// Two effects that give one condition: it stays until the second ends.
func TestAConditionOfTwoEffectsStaysUntilTheSecondEnds(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	first, second := a.giveByEffect(t, e, paralyzedCondition, "Goblin"), a.giveByEffect(t, e, "spell:hold-person", "Goblin")
	res, err := a.master.lasting.ListLastingEffects(t.Context(), connect.NewRequest(&playv1.ListLastingEffectsRequest{CampaignId: a.campaignID, EncounterId: e.GetId()}))
	if err != nil {
		t.Fatalf("ListLastingEffects() error = %v", err)
	}
	for _, id := range []string{first, second} {
		if !slices.ContainsFunc(res.Msg.GetEffects(), func(card *playv1.LastingEffect) bool { return card.GetId() == id }) {
			t.Fatal("the Goblin does not have both effects")
		}
	}
	a.endByID(t, e, first)
	a.wantHas(t, "after the first", "Goblin", paralyzedCondition, true)
	a.endByID(t, e, second)
	a.wantHas(t, "after the second", "Goblin", paralyzedCondition, false)
}
