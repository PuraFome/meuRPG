package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What the master changes back by its own control (a cover, hiding a creature, "Ajustar") does not close the road back.

// hitOnGoblin is Toren's attack that hit the Goblin, the last action.
func hitOnGoblin(t *testing.T) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.h.roller.queue(18)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", inAppRoll)
	return a, e, a.log(t, a.master, e).GetUndoableEventId()
}

// masterHides is the master hiding or showing the combatant.
func (a *armed) masterHides(t *testing.T, e *playv1.Encounter, label string, hidden bool) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Hidden: hidden,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(%s, %v) error = %v", label, hidden, err)
	}
}

// wantUndone takes the action back and requires that there is nothing of it left to take back.
func (a *armed) wantUndone(t *testing.T, e *playv1.Encounter, last string) {
	t.Helper()
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != last {
		t.Fatalf("undoable event = %q, want %q", got, last)
	}
	if err := a.undo(t, a.master, e, last); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got == last {
		t.Errorf("the action is still the one to undo")
	}
}

func (a *armed) goblinHP(t *testing.T) int {
	t.Helper()
	return a.countOf(t, `SELECT hp_current FROM combatants WHERE id = $1`, a.id(t, "Goblin"))
}

func TestUndoPassesOverACoverMarked(t *testing.T) {
	t.Parallel()
	a, e, last := hitOnGoblin(t)
	if _, err := a.master.combat.SetCombatantCover(t.Context(), connect.NewRequest(&playv1.SetCombatantCoverRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Cover: playv1.CoverDegree_COVER_DEGREE_HALF,
	})); err != nil {
		t.Fatalf("SetCombatantCover() error = %v", err)
	}
	a.wantUndone(t, e, last)
	if got := byLabel(t, a.get(t, a.master), "Goblin").GetCoverMark(); got != playv1.CoverDegree_COVER_DEGREE_HALF {
		t.Errorf("cover after the undo = %v, want the one marked", got)
	}
}

func TestUndoPassesOverACreatureHidden(t *testing.T) {
	t.Parallel()
	a, e, last := hitOnGoblin(t)
	a.masterHides(t, e, "Goblin", true)
	a.wantUndone(t, e, last)
	if !byLabel(t, a.get(t, a.master), "Goblin").GetHidden() {
		t.Error("the Goblin is shown after the undo, want it hidden still")
	}
}

func TestUndoPassesOverACreatureShown(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.masterHides(t, e, "Goblin", true)
	before := a.goblinHP(t)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(2)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	last := a.log(t, a.master, e).GetUndoableEventId()
	a.masterHides(t, e, "Goblin", false)
	a.wantUndone(t, e, last)
	if byLabel(t, a.get(t, a.master), "Goblin").GetHidden() || a.goblinHP(t) != before {
		t.Errorf("after the undo the Goblin has %d hit points, hidden %v, want %d and shown", a.goblinHP(t), byLabel(t, a.get(t, a.master), "Goblin").GetHidden(), before)
	}
}

func TestUndoPassesOverACorrectionOfAnotherCharacter(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e, last := appliedDamageOnToren(t, a)
	hurt := a.vitals(t, a.toren).GetHitPointsCurrent()
	a.correct(t, a.pens, hpIs(3))
	a.wantUndone(t, e, last)
	if got := a.vitals(t, a.pens).GetHitPointsCurrent(); got != 3 {
		t.Errorf("Pensantus has %d hit points after the undo, want the corrected 3", got)
	}
	if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got <= hurt {
		t.Errorf("Toren has %d hit points after the undo, want more than %d: the damage went back", got, hurt)
	}
}

func TestUndoIsRefusedAfterACorrectionOfTheHitPointsTheActionWrote(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e, last := appliedDamageOnToren(t, a)
	healed := a.vitals(t, a.toren).GetHitPointsCurrent() + 2
	a.correct(t, a.toren, hpIs(healed))
	err := a.undo(t, a.master, e, last)
	wantCode(t, "UndoLastAction after the correction", err, connect.CodeFailedPrecondition)
	if b := blockedOf(t, err); b.GetReason() != playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED {
		t.Errorf("reason = %v, want UNDO_TARGET_CHANGED", b.GetReason())
	}
	if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got != healed {
		t.Errorf("hit points = %d after the refused undo, want %d: nothing is written", got, healed)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != last {
		t.Errorf("the damage is no longer the last action after a refused undo")
	}
}

// The undo of a cast gives back the one slot the cast spent from the count the master left.
func TestUndoOfACastAfterACorrectionOfTheSlots(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, abilities(10, 14, 12, 16, 10), nil, []string{fireBolt},
			[]string{magicMissileSpell}, []string{magicMissileSpell})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	e := a.threeAndAGoblin(t)
	a.mustEndTurn(t, a.caio, e)
	a.mustCast(t, a.ana, e, "Pensantus", magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Goblin", 3)}, noCastRoll)
	last := a.log(t, a.master, e).GetUndoableEventId()
	a.correct(t, a.pens, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.SpellSlotsUsed = []*playv1.SpellSlotsUsed{{Level: 1, Used: 3}}
	})
	a.wantUndone(t, e, last)
	if got := usedSlots(a.vitals(t, a.pens), 1); got != 2 {
		t.Errorf("slots used after the undo = %d, want 2: the corrected 3 less the cast's one", got)
	}
}

func TestACorrectionClosesAnActionThatKeptNoHitPoints(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e, last := appliedDamageOnToren(t, a)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE session_events SET payload = payload - 'hp_kept' - 'holds' WHERE id = $1`, last); err != nil {
		t.Fatalf("make the event an older one: %v", err)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != last {
		t.Fatalf("undoable event = %q before the correction, want %q", got, last)
	}
	a.correct(t, a.pens, hpIs(3))
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("undoable event = %q after the correction, want none", got)
	}
}

// A concentration that ends at 0 hit points takes its effects, and the line of each ended effect closes the road.
func TestACorrectionThatEndsTheEffectsOfAConcentrationClosesTheRoad(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren", "Pensantus"), noCastRoll)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if a.log(t, a.master, e).GetUndoableEventId() == "" {
		t.Fatal("nothing to undo before the correction: the rest proves nothing")
	}
	a.correct(t, a.bri, hpIs(0))
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("undoable event = %q, want none", got)
	}
}

// A failed death save writes no hit points. After an "Ajustar" that gives them, its undo is refused.
func TestUndoOfADeathSaveIsRefusedAfterACorrectionThatGaveHitPoints(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.passTo(t, e, "Toren")
	a.correct(t, a.toren, hpIs(0))
	if _, err := a.endTurn(t, a.master, e, true); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	a.passTo(t, e, "Toren")
	withCounts(t, a, 0, 1)
	if _, err := a.deathSave(t, a.caio, e, "Toren", deathFace(5)); err != nil {
		t.Fatalf("RollDeathSave(5) error = %v", err)
	}
	wantTally(t, a, "Toren", deathTally{failures: 2})
	last := lastUndoable(t, a)
	a.correct(t, a.toren, hpIs(5))
	a.wantRefused(t, e, last, "Toren")
	wantTally(t, a, "Toren", deathTally{hp: 5})
}

// The same with a damage taken at 0 hit points.
func TestUndoOfADamageAtZeroIsRefusedAfterACorrectionThatGaveHitPoints(t *testing.T) {
	t.Parallel()
	a, e, id := zeroHPHit(t, false, 0, 0)
	withCounts(t, a, 0, 1)
	zeroHPApply(t, a, e, id, 4)
	wantTally(t, a, "Toren", deathTally{failures: 2})
	last := lastUndoable(t, a)
	a.correct(t, a.toren, hpIs(5))
	a.wantRefused(t, e, last, "Toren")
	wantTally(t, a, "Toren", deathTally{hp: 5})
}

// A cast that replaced the caster's concentration, then an "Ajustar" to 0: the undo would leave him concentrating at 0.
func TestUndoIsRefusedWhenItWouldGiveAConcentrationToACharacterAtZero(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.concentrate(t, "Pensantus", webSpell)
	a.h.roller.queue(20) // the Goblin saves: the new spell has no effect to end
	a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
	last := lastUndoable(t, a)
	a.correct(t, a.pens, hpIs(0))
	err := a.undo(t, a.master, e, last)
	wantCode(t, "UndoLastAction after the correction", err, connect.CodeFailedPrecondition)
	b := blockedOf(t, err)
	if b.GetReason() != playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED || !slices.Equal(b.GetCombatantIds(), []string{a.id(t, "Pensantus")}) {
		t.Errorf("refusal = %v %v, want UNDO_TARGET_CHANGED naming Pensantus", b.GetReason(), b.GetCombatantIds())
	}
	if got := a.concentrationAs(t, a.master, "Pensantus"); got != "" {
		t.Errorf("Pensantus concentrates on %q after the refused undo, want none", got)
	}
	if got := usedSlots(a.vitals(t, a.pens), 2); got != 1 {
		t.Errorf("slots used after the refused undo = %d, want 1: nothing is written", got)
	}
}

// A correction that takes the beast to 0 ends the form. Entering it kept no hit points, so the correction closes the
// road to that action; the undo of a later one leaves the druid in its own shape.
func TestUndoAfterACorrectionEndedABeastForm(t *testing.T) {
	t.Parallel()
	beastToZero := func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(0)) }
	t.Run("the action that entered the form", func(t *testing.T) {
		t.Parallel()
		s := newShapers(t)
		e := s.fight(t)
		s.mustAssume(t, s.bia, s.bri, wolfKey)
		last := s.log(t, s.master, e).GetUndoableEventId()
		s.correct(t, s.bri, beastToZero)
		if got := s.log(t, s.master, e).GetUndoableEventId(); got != "" {
			t.Errorf("undoable event = %q after the correction, want none", got)
		}
		wantEncounterBlocked(t, s.undo(t, s.master, e, last), blockedNothingToUndo)
	})
	t.Run("another action", func(t *testing.T) {
		t.Parallel()
		s := newShapers(t)
		e := s.fight(t)
		s.mustAssume(t, s.bia, s.bri, wolfKey)
		if _, err := s.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		last := s.log(t, s.master, e).GetUndoableEventId()
		s.correct(t, s.bri, beastToZero)
		s.wantUndone(t, e, last)
		if got := s.vitals(t, s.bri).GetWildShape(); got != nil {
			t.Errorf("form after the undo = %v, want none", got)
		}
	})
}
