package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Snapshot scenarios (undoWatch) of actions that end an effect, a state, a zone or a form. The
// PROBE lines read what the app does on a call after the undo.

// probeNextUndo logs whether the log offers another undo and what the call answers.
func probeNextUndo(t *testing.T, a *armed, what string) {
	t.Helper()
	e := a.get(t, a.master)
	id := a.log(t, a.master, e).GetUndoableEventId()
	if id == "" {
		t.Logf("PROBE %s: the undoable event id is empty", what)
		return
	}
	t.Logf("PROBE %s: UndoLastAction() error = %v", what, a.undo(t, a.master, e, id))
}

// A druid holds a Moonbeam on the map and the last action was Pensantus's attack. The master ends
// the concentration; the undo should bring back the concentration and the zone.
func TestUndoOfEndingConcentrationBringsTheZoneBack(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 7), nil)
	e := c.passTo(t, c.get(t, c.master), "Pensantus")
	c.mustAttack(t, c.ana, e, "Pensantus", fireBolt, "Ogro", d20(2))
	c.oneZone(t, c.master, moonbeamKey)
	w := newUndoWatch(t, c.armed)

	w.run(t, "ending the concentration of a Moonbeam", nil, func() {
		if _, err := c.conditions(t, c.master, e, "Toren", nil, false, true); err != nil {
			t.Fatalf("SetCombatantConditions() error = %v", err)
		}
		if zs := zonesOf(c.get(t, c.master), moonbeamKey); len(zs) != 0 {
			t.Fatalf("Moonbeam zones after ending the concentration = %v, want none", zs)
		}
	})
	t.Logf("PROBE zones after the undo: %d", len(zonesOf(c.get(t, c.master), moonbeamKey)))
	probeNextUndo(t, c.armed, "the undo of the attack")
}

// Brisa concentrates on Resistance on Toren and the last action was the master's damage on the
// Goblin. Toren's save against Burning Hands spends the die; the undo of the cast should give the
// effect and the concentration back.
func TestUndoOfSpellCastSpendingResistanceGivesItBack(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.mustAddEffect(t, e, resistanceKey, []string{"Toren"}, withCaster(t, a, "Brisa"))
	if got := byLabel(t, a.get(t, a.master), "Brisa").GetConcentrationSpell(); got != resistanceKey {
		t.Fatalf("Brisa concentrates on %q, want Resistance", got)
	}
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	w := newUndoWatch(t, a)

	w.run(t, "a save that spends Resistance", nil, func() {
		a.h.roller.queue(3, 2) // Toren's d20 and the d4
		a.mustCast(t, a.ana, e, "Pensantus", burningHands, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
		if cardOf(t, byLabel(t, a.get(t, a.master), "Toren"), resistanceKey) != nil {
			t.Fatal("Toren still has Resistance after the save")
		}
	})
	resistanceProbe(t, a, "after the first undo")
	probeNextUndo(t, a, "the second undo")
	resistanceProbe(t, a, "after the second undo")
	probeNextUndo(t, a, "the third undo")
	t.Logf("PROBE the Goblin's hit points after the third undo: %d", byLabel(t, a.get(t, a.master), "Goblin").GetHitPointsCurrent())
}

// resistanceProbe logs whether Toren has Resistance and what Brisa concentrates on.
func resistanceProbe(t *testing.T, a *armed, when string) {
	t.Helper()
	e := a.get(t, a.master)
	t.Logf("PROBE %s: Toren has Resistance = %v, Brisa concentrates on %q", when,
		cardOf(t, byLabel(t, e, "Toren"), resistanceKey) != nil, byLabel(t, e, "Brisa").GetConcentrationSpell())
}

// Goblin 2 concentrates on Hold Person on Brisa, outside a Fireball. The damage rolled for
// Goblin 1 kills every target; the undo should give all hit points and the Hold Person back.
func TestUndoOfAreaDamageGivesAnotherTargetsConcentrationBack(t *testing.T) {
	t.Parallel()
	c := newAreaCave(t)
	e := c.areaFight(t)
	c.mustAddEffect(t, e, holdPerson, []string{"Brisa"}, withCaster(t, c.armed, "Goblin 2"))
	c.h.roller.queue(1, 1, 1, 1) // the saves all fail
	cast := c.mustCastArea(t, c.ana, "Pensantus", fireball, slotOfLevel(3), at(20, 7), nil)
	pendings := cast.GetCast().GetPendingDamages()
	i := slices.IndexFunc(pendings, func(p *playv1.PendingDamage) bool { return p.GetTargetId() == c.id(t, "Goblin 1") })
	if i < 0 {
		t.Fatalf("no pending damage for Goblin 1 in %v", pendings)
	}
	w := newUndoWatch(t, c.armed)

	w.run(t, "a Fireball that kills the concentrating Goblin", nil, func() {
		c.h.roller.queue(2, 2, 2, 2, 2, 2, 2, 2)
		c.mustDamage(t, c.ana, e, pendings[i].GetId(), inAppDamage)
		now := c.get(t, c.master)
		if got := byLabel(t, now, "Goblin 2").GetConcentrationSpell(); got != "" {
			t.Fatalf("Goblin 2 concentrates on %q after the damage, want none", got)
		}
		if cardOf(t, byLabel(t, now, "Brisa"), holdPerson) != nil {
			t.Fatal("Brisa is still held after Goblin 2 fell")
		}
	})
}

// Brisa rages in a frenzy with 5 hit points and no exhaustion, and a damage that takes her to 0
// waits. The undo of applying it should give the hit points and the rage back, with exhaustion 0.
func TestUndoOfDamageEndingAFrenziedRageGivesTheRageBack(t *testing.T) {
	t.Parallel()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	if _, err := a.rage(t, e, true); err != nil {
		t.Fatalf("TakeAction(Rage, frenzy) error = %v", err)
	}
	a.mustAttack(t, a.bia, e, "Brisa", battleaxe, "Goblin", d20(2)) // an attack keeps the rage
	e = a.passTo(t, e, "Goblin")
	a.hurt(t, a.bri, 5)
	hit := a.mustAttack(t, a.master, e, "Goblin", sword, "Brisa", d20(20))
	id := hit.GetPendingDamage().GetId()
	a.h.roller.queue(6, 6)
	a.mustDamage(t, a.master, e, id, inAppDamage) // halved by the rage, still more than 5
	w := newUndoWatch(t, a)

	w.run(t, "a damage that takes a frenzied barbarian to 0", nil, func() {
		if _, err := a.settle(t, a.master, e, id, true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
		if hp, chip := a.vitals(t, a.bri).GetHitPointsCurrent(), frenzyChip(t, a.get(t, a.master)); hp != 0 || chip != nil {
			t.Fatalf("Brisa has %d hit points and rage %v, want 0 and no rage", hp, chip)
		}
		if got := a.brisasExhaustion(t); got != 1 {
			t.Fatalf("exhaustion after the frenzy ended = %d, want 1", got)
		}
	})
	probeNextUndo(t, a, "the undo of the damage roll")
}

// A druid in a beast form, with hurt beast hit points, is made unconscious by the master. The undo
// should give back the form, its hit points and the clock.
func TestUndoOfUnconsciousConditionGivesTheBeastFormBack(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	e := s.fight(t)
	s.mustAssume(t, s.bia, s.bri, wolfKey)
	s.correct(t, s.bri, func(r *playv1.AdjustCharacterVitalsRequest) { r.WildShapeHitPointsCurrent = new(int32(6)) })
	w := newUndoWatch(t, s.armed)

	w.run(t, "Unconscious on a druid in a beast form", nil, func() {
		s.setConditions(t, e, "Sálvia", unconscious)
		if got := s.vitals(t, s.bri).GetWildShape(); got != nil {
			t.Fatalf("Sálvia's form after Unconscious = %v, want none", got)
		}
	})
}

// A monk took the Dodge action and then Patient Defense. The undo of Patient Defense should give
// back the ki and the bonus action and leave the first Dodge.
func TestUndoOfPatientDefenseKeepsTheEarlierDodge(t *testing.T) {
	t.Parallel()
	c := monkCave(t)
	e := c.fight(t)
	if _, err := c.action(t, c.caio, e, "Toren", "standard:dodge"); err != nil {
		t.Fatalf("TakeAction(dodge) error = %v", err)
	}
	w := newUndoWatch(t, c.armed)

	w.run(t, "Patient Defense after a Dodge", nil, func() {
		if _, err := c.action(t, c.caio, e, "Toren", patient); err != nil {
			t.Fatalf("TakeAction(patient defense) error = %v", err)
		}
		if !c.who(t, c.master, "Toren").GetBonusActionUsed() {
			t.Fatal("Patient Defense did not spend the bonus action")
		}
	})
	dodging := slices.ContainsFunc(c.who(t, c.master, "Toren").GetStates(), func(s *playv1.CombatantEffect) bool {
		return s.GetKind() == playv1.CombatantStateKind_COMBATANT_STATE_KIND_DODGING
	})
	t.Logf("PROBE Toren still dodges after the undo: %v", dodging)
}

// Toren has a table state that ends when incapacitated. The undo of the damage that takes him to 0
// should turn the state on again with its rounds and what it gives.
func TestUndoOfDamageEndingATableStateTurnsItOnAgain(t *testing.T) {
	t.Parallel()
	r := newStanceRig(t, stanceEffects("10", "incapacitated"))
	r.mustToggle(t, stanceName, false)
	e := r.a.passTo(t, r.a.get(t, r.a.master), "Goblin")
	r.a.hurt(t, r.a.toren, 1)
	id := r.a.mustAttack(t, r.a.master, e, "Goblin", sword, "Toren", d20(20)).GetPendingDamage().GetId()
	r.a.h.roller.queue(6, 6)
	r.a.mustDamage(t, r.a.master, e, id, inAppDamage)
	w := newUndoWatch(t, r.a)

	w.run(t, "a damage to 0 that ends a table state", nil, func() {
		if _, err := r.a.settle(t, r.a.master, e, id, true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
		if got := r.states(t); len(got) != 0 {
			t.Fatalf("states at 0 hit points = %v, want none", got)
		}
	})
}

// A raging barbarian has not attacked or taken damage since her last turn. She attacks, the master
// undoes it and she ends the turn: the turn should ask about the rage.
func TestUndoOfAttackDoesNotKeepTheRageAtTurnEnd(t *testing.T) {
	t.Parallel()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	if _, err := a.rage(t, e, false); err != nil {
		t.Fatalf("TakeAction(Rage) error = %v", err)
	}
	a.mustAttack(t, a.bia, e, "Brisa", battleaxe, "Goblin", d20(2)) // keeps the rage past this turn
	e = a.passTo(t, a.mustEndTurnDiscarding(t, e), "Brisa")
	if byLabel(t, a.get(t, a.master), "Brisa").GetAttackedHostileSinceLastTurn() {
		t.Fatal("Brisa already counts as having attacked at the start of her turn")
	}
	w := newUndoWatch(t, a)

	w.run(t, "an attack by a raging barbarian", nil, func() {
		a.mustAttack(t, a.bia, e, "Brisa", battleaxe, "Goblin", d20(2))
		if !byLabel(t, a.get(t, a.master), "Brisa").GetAttackedHostileSinceLastTurn() {
			t.Fatal("the attack did not count to keep the rage")
		}
	})
	after, err := a.endTurn(t, a.bia, a.get(t, a.bia), false)
	t.Logf("PROBE EndTurn() error = %v", err)
	t.Logf("PROBE the turn asks about Brisa's rage: %v", after.GetRagePendingCombatantId() == a.id(t, "Brisa"))
	t.Logf("PROBE Brisa still rages: %v", frenzyChip(t, a.get(t, a.master)) != nil)
}
