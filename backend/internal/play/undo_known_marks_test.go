package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Snapshot scenarios (undoWatch) of actions whose undo has marks, holds, clocks or records of its
// own to give back. The PROBE lines read what the app does on a call after the undo.

// A Hobgoblin holds Toren after its attack. The master takes the Hobgoblin to 0 hit points; the
// undo should give its hit points back and leave Toren held.
func TestUndoOfDefeatingTheGrapplerKeepsTheGrapple(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{})
	c.grappledByAttack(t, "Toren", 14)
	w := newUndoWatch(t, a)

	w.run(t, "defeating the creature that holds Toren", nil, func() {
		if _, err := a.adjustHP(t, c.refresh(t), c.hob, damageHP(99)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if c.hasCondition(t, "Toren", condGrappled) || len(c.state(t, a.master).GetGrapples()) != 0 {
			t.Fatal("the grapple did not end when its grappler fell")
		}
	})
}

// The master gives Toren advantage on a request, and Toren attacks with it. The undo of the attack
// should leave the answer usable for the same attack.
func TestUndoOfAttackUsingARollModeAnswerKeepsTheAnswer(t *testing.T) {
	t.Parallel()
	a, e := rollsTable(t)
	e = a.passTo(t, e, "Toren")
	req, err := a.requestMode(t, a.caio, e, "Toren", rapier, "Goblin", playv1.RollMode_ROLL_MODE_ADVANTAGE, "ele está distraído")
	if err != nil {
		t.Fatalf("RequestRollMode() error = %v", err)
	}
	if err := a.answerMode(t, a.master, e, req.GetId(), playv1.RollMode_ROLL_MODE_ADVANTAGE); err != nil {
		t.Fatalf("AnswerRollModeRequest() error = %v", err)
	}
	use := func(r *playv1.RollAttackRequest) { r.RollModeRequestId, r.D20Faces = req.GetId(), []int32{4, 17} }
	w := newUndoWatch(t, a)

	w.run(t, "an attack with the master's roll mode answer", nil, func() {
		res := a.mustAttack(t, a.caio, e, "Toren", rapier, "Goblin", use)
		if got := res.GetRoll().GetMode(); got != playv1.RollMode_ROLL_MODE_ADVANTAGE {
			t.Fatalf("roll mode = %v, want the master's advantage", got)
		}
		for _, r := range a.get(t, a.master).GetRollModeRequests() {
			if r.GetId() == req.GetId() && r.GetStatus() == playv1.RollModeRequestStatus_ROLL_MODE_REQUEST_STATUS_ANSWERED {
				t.Fatal("the request is still answered after the attack used it")
			}
		}
	})
	_, err = a.attack(t, a.caio, a.get(t, a.master), "Toren", rapier, "Goblin", use)
	t.Logf("PROBE RollAttack() with the same request after the undo: error = %v", err)
}

// A druid in a beast form has 5 minutes of it left. A damage fells the beast and takes the druid to
// 0; the undo should give the form back with those 5 minutes.
func TestUndoOfDamageFellingADruidThroughTheBeastFormKeepsTheClock(t *testing.T) {
	t.Parallel()
	s := newShapers(t)
	a := s.armed
	s.fight(t)
	e := s.mustAssume(t, s.bia, s.bri, wolfKey).GetEncounter()
	s.correct(t, s.bri, func(r *playv1.AdjustCharacterVitalsRequest) {
		hpIs(5)(r)
		r.WildShapeHitPointsCurrent = new(int32(1))
	})
	s.setEndsRound(t, 51) // round 1: 50 rounds are 5 minutes
	hit := a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Sálvia", func(r *playv1.RollAttackRequest) {
		r.Roll = &playv1.RollAttackRequest_D20Face{D20Face: 15}
		r.AsReaction = true
	})
	id := a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6)).GetPendingDamage().GetId()
	w := newUndoWatch(t, a)

	w.run(t, "a damage that fells the beast and the druid", nil, func() {
		if _, err := a.settle(t, a.master, e, id, true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
		if v := a.vitals(t, s.bri); v.GetWildShape() != nil || v.GetHitPointsCurrent() != 0 {
			t.Fatalf("Sálvia after the damage = %v, want her own shape at 0 hit points", v)
		}
	})
}

// A hidden Pensantus casts Misty Step onto a trap, which fires. The undo of the firing alone should
// leave her on the square with the hiding ended by the cast.
func TestUndoOfTrapFiredByATeleportKeepsTheHidingEnded(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newMistyCave(t))
	r.trap(t, "Fosso Dourado", 9, 7, pit("1d6"))
	c := &cx{armed: r.armed, e: r.areaFight(t)}
	c.mustResolveHide(t, c.mustHide(t, r.ana, "Pensantus", "", 14).GetId(), nil)
	if len(c.state(t, r.master).GetHiddenIds()) != 1 {
		t.Fatal("Pensantus is not hidden before the cast")
	}
	w := newUndoWatch(t, r.armed)

	w.run(t, "a trap fired by a Misty Step from hiding", nil, func() {
		r.h.roller.queue(4)
		if _, err := r.misty(t, r.ana, at(9, 7)); err != nil {
			t.Fatalf("CastSpell(Misty Step) error = %v", err)
		}
		if len(r.trapDamages(t)) != 1 || len(c.state(t, r.master).GetHiddenIds()) != 0 {
			t.Fatal("the cast did not fire the trap and end the hiding")
		}
	})
	t.Logf("PROBE hidden after the undo of the firing: %d", len(c.state(t, r.master).GetHiddenIds()))
	t.Logf("PROBE Pensantus's square after the undo of the firing: %v", r.squareOf(t, r.master, "Pensantus"))
	probeNextUndo(t, r.armed, "the undo of the cast")
	t.Logf("PROBE hidden after the undo of the cast: %d", len(c.state(t, r.master).GetHiddenIds()))
	t.Logf("PROBE Pensantus's square after the undo of the cast: %v", r.squareOf(t, r.master, "Pensantus"))
}

// A Goblin that fell in round 2, and that the master marked against Revivify, is healed by mistake
// in round 6. The undo should give back its death as it was.
func TestUndoOfHealingADefeatedCreatureKeepsItsTimeOfDeath(t *testing.T) {
	t.Parallel()
	a, e := newMortuary(t)
	a.execSQL(t, `UPDATE encounters SET round = 2 WHERE id = $1`, e.GetId())
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(99)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints(damage) error = %v", err)
	}
	if _, err := a.master.revivify.SetRevivifyBlocked(t.Context(), connect.NewRequest(&playv1.SetRevivifyBlockedRequest{
		CampaignId: a.campaignID, Target: &playv1.SetRevivifyBlockedRequest_CombatantId{CombatantId: a.id(t, "Goblin")}, Blocked: true,
	})); err != nil {
		t.Fatalf("SetRevivifyBlocked() error = %v", err)
	}
	a.execSQL(t, `UPDATE encounters SET round = 6 WHERE id = $1`, e.GetId())
	e = a.passTo(t, a.get(t, a.master), "Ilaria") // another place in the order than the death's
	w := newUndoWatch(t, a)

	w.run(t, "a heal of a defeated creature", nil, func() {
		if _, err := a.adjustHP(t, e, "Goblin", healHP(5)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(heal) error = %v", err)
		}
		if byLabel(t, a.get(t, a.master), "Goblin").GetDefeated() {
			t.Fatal("the heal did not stand the Goblin up")
		}
	})
}

// Pensantus concentrates on Haste on ten creatures, more than an event keeps undo helpers for. The
// master ends the concentration; the undo should give every effect back and take the lethargy away.
func TestUndoOfEndingAConcentrationOnTenCreaturesTakesTheLethargyAway(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 7)
	targets := []string{"Toren", "Pensantus", "Brisa", "Goblin 1", "Goblin 2", "Goblin 3", "Goblin 4", "Goblin 5", "Goblin 6", "Goblin 7"}
	a.mustAddEffect(t, e, "spell:haste", targets, func(r *playv1.AddLastingEffectRequest) {
		withCaster(t, a, "Pensantus")(r)
		r.PlayerLabel = "Velocidade do grupo de Toren" // every row keeps it, which makes the event larger
	})
	w := newUndoWatch(t, a)

	w.run(t, "ending a concentration on ten creatures", nil, func() {
		if _, err := a.conditions(t, a.master, e, "Pensantus", nil, false, true); err != nil {
			t.Fatalf("SetCombatantConditions() error = %v", err)
		}
		if cardOf(t, byLabel(t, a.get(t, a.master), "Goblin 7"), "spell:haste") != nil {
			t.Fatal("Goblin 7 still has Haste")
		}
		probeEventSize(t, a, eventConditionsSet)
	})
	probeNextUndo(t, a, "the call after the undo")
}

// probeEventSize logs the size of the latest event of a kind and which undo helpers it keeps.
func probeEventSize(t *testing.T, a *armed, kind string) {
	t.Helper()
	var size int
	var ended, follow, followLines bool
	if err := a.h.pool.QueryRow(t.Context(), `SELECT octet_length(payload::text), payload ? 'ended_lines', payload ? 'follow_ups', payload ? 'follow_up_lines'
		FROM session_events WHERE kind = $1 ORDER BY seq DESC LIMIT 1`, kind).Scan(&size, &ended, &follow, &followLines); err != nil {
		t.Fatalf("read the size of the %s event: %v", kind, err)
	}
	t.Logf("PROBE the event takes %d bytes; keeps ended_lines %v, follow_ups %v, follow_up_lines %v", size, ended, follow, followLines)
}
