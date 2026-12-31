package play

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a change that passed a held turn gives the turn back too, with what the next start wrote.

// heldGoblin is the druid's fight in the first round, with a Moonbeam cast and the goblin's turn, the last of the round, ended
// and held by the save of Hold Person.
func heldGoblin(t *testing.T) (*cave, *playv1.Encounter) {
	t.Helper()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(18, 3), nil)
	e = c.passTo(t, e, "Goblin")
	c.mustAddEffect(t, e, holdPerson, []string{"Goblin"}, c.rounds(t, 10, "Goblin"))
	c.mustEndTurnRaw(t, e)
	c.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open' AND kind = 'effect_save'`)
	return c, e
}

// theFallIsUndone takes the held goblin to 0 hit points, which passes the turn, and takes the damage back: the combat is as
// before it, and written counts what only the next start writes.
func theFallIsUndone(t *testing.T, c *cave, e *playv1.Encounter, written string) {
	t.Helper()
	w := newUndoWatch(t, c.armed)
	n := c.countOf(t, written)
	w.run(t, "a damage that passes the held turn", nil, func() {
		if _, err := c.adjustHP(t, e, "Goblin", damageHP(999)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if got := labelOnTurn(c.get(t, c.master)); got != "Toren" {
			t.Fatalf("on turn after the damage = %q, want Toren", got)
		}
		if c.countOf(t, written) <= n {
			t.Fatalf("the next start added nothing to %q: the case is not the one under test", written)
		}
	})
	if got := labelOnTurn(c.get(t, c.master)); got != "" {
		t.Errorf("on turn after the undo = %q, want the turn held by the goblin's save", got)
	}
}

func TestUndoPassedTurn_AnEffectThatEndedAtTheNextStartComesBack(t *testing.T) {
	t.Parallel()
	c, e := heldGoblin(t)
	c.mustAddEffect(t, e, blessKey, []string{"Ogro"}, c.rounds(t, 10, "Ogro"))
	c.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'start_of_turn', ends_round = 2 WHERE source_key = $2`,
		c.id(t, "Toren"), blessKey)
	theFallIsUndone(t, c, e, `SELECT count(*) FROM session_events WHERE kind = 'lasting_effect_ended' AND payload->'lasting'->>'key' = '`+blessKey+`'`)
}

func TestUndoPassedTurn_AnAreaOutOfTimeAtTheNextStartComesBack(t *testing.T) {
	t.Parallel()
	c, e := heldGoblin(t)
	c.execSQL(t, `UPDATE spell_zones SET ends_round = 2`)
	theFallIsUndone(t, c, e, `SELECT count(*) FROM spell_zones WHERE ended_at IS NOT NULL`)
}

// The dragon's turn waits for its own save and for a concentration save the master asked: the answer that comes last passes
// the turn, and its undo gives the turn back and asks that save again.
func TestUndoPassedTurn_AConcentrationSaveAnsweredLast(t *testing.T) {
	t.Parallel()
	a, e, save := heldDragon(t)
	a.concentrate(t, "Toren", webSpell)
	if _, err := a.askConcentration(t, a.master, e, "Toren", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	a.h.roller.queue(19)
	if _, err := a.rollEffectSave(t, a.master, e, save.GetId(), func(r *playv1.RollEffectSaveRequest) {
		r.Roll = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}
	}); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	asked := a.concentrationSaves(t)
	if got := labelOnTurn(a.get(t, a.master)); got != "" || len(asked) != 1 {
		t.Fatalf("on turn = %q with %d concentration saves, want the turn held by one", got, len(asked))
	}
	w := newUndoWatch(t, a)

	w.run(t, "the concentration save that passes the turn", nil, func() {
		if _, err := a.resolveConcentration(t, a.master, e, asked[0], concentrationFace(20)); err != nil {
			t.Fatalf("ResolveConcentrationSave() error = %v", err)
		}
		if got := labelOnTurn(a.get(t, a.master)); got == "" {
			t.Fatal("nobody is on turn after the last answer, want the turn passed")
		}
	})
	if got := labelOnTurn(a.get(t, a.master)); got != "" {
		t.Errorf("on turn after the undo = %q, want the turn held by the save", got)
	}
}

// The answer to an area's save at the end of a turn is no step of its own: with the turn it passed, it goes back with the end
// that asked it.
func TestUndoPassedTurn_AnAreasAnswerGoesBackWithTheEnd(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int32{"the save made": 20, "the save failed": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := sphereCave(t)
			c.zoneFight(t)
			c.castSphere(t, 2, 4, 8)
			w := newUndoWatch(t, c.armed)
			before := w.picture(t)
			c.mustEndTurnRaw(t, c.get(t, c.master))
			end := c.log(t, c.master, c.get(t, c.master)).GetUndoableEventId()
			c.h.roller.queue(2, 3)
			if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE).GetId(), effectSaveFace(face)); err != nil {
				t.Fatalf("RollEffectSave() error = %v", err)
			}
			c.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended' AND payload->'after_save' = 'true'`)
			if got := c.log(t, c.master, c.get(t, c.master)).GetUndoableEventId(); got != end {
				t.Fatalf("the log offers %q after the answer, want the end %q", got, end)
			}
			c.undoLast(t)
			// The answered question stays as the record of its answer, as after the undo of a move of the area.
			rest := slices.DeleteFunc(difference(before, w.picture(t)), func(l string) bool { return strings.HasPrefix(l, "+ db/reaction_windows[") })
			if len(rest) != 0 {
				t.Errorf("after the undo the picture differs: %v", rest)
			}
			c.wantWritten(t, `SELECT count(*) FROM session_events u JOIN session_events e ON u.payload->'undone_also' ? e.id::TEXT
				WHERE u.kind = 'action_undone' AND e.kind = 'turn_ended'`)
		})
	}
}

// The master ends a concentration whose asked save was the last thing the held turn waited for: the undo asks that save again,
// so the turn waits, and does not pass once more.
func TestUndoPassedTurn_AnEndedConcentrationAsksItsSaveAgain(t *testing.T) {
	t.Parallel()
	a, e := toldFight(t, "Dragão", toldHolding{})
	a.execSQL(t, `UPDATE combatants SET hidden = false WHERE id = $1`, a.id(t, "Dragão")) // a hidden one's save holds nothing
	if _, err := a.askConcentration(t, a.master, e, "Dragão", 10, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET turn_state = 'ended' WHERE encounter_id = $1 AND turn_state = 'acting'`, e.GetId())
	newUndoWatch(t, a).run(t, "the end of the concentration", nil, func() {
		a.endConcentrationOf(t, e, "Dragão")
		a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended' AND payload->'after_save' = 'true'`)
	})
}

// The master ends the turn over a hit that waits for the mage's Shield: the first undo gives the turn back with the damage still
// dropped, the second gives the damage back and its question waits again, so the Shield can still be used.
func TestUndoTurnEnd_TheQuestionOfADroppedDamageWaitsAgainWithIt(t *testing.T) {
	t.Parallel()
	a, e := mageFight(t)
	w := newUndoWatch(t, a)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Mago", d20(9))
	before := w.picture(t)
	asked := a.windowOf(t, a.master, shieldKind)
	if asked == nil {
		t.Fatal("no Shield is asked: the case is not the one under test")
	}
	a.mustEndTurnDiscarding(t, e)
	a.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status <> 'open'`)

	a.undoLast(t, a.get(t, a.master))
	if got := labelOnTurn(a.get(t, a.master)); got != "Toren" {
		t.Errorf("on turn after the first undo = %q, want Toren", got)
	}
	a.wantWritten(t, `SELECT count(*) FROM pending_damages WHERE status = 'discarded'`)
	if got := a.windowOf(t, a.master, shieldKind); got != nil {
		t.Errorf("the Shield of a damage still dropped is asked: %v", got)
	}

	a.undoLast(t, a.get(t, a.master))
	if rest := difference(before, w.picture(t)); len(rest) != 0 {
		t.Errorf("after the second undo the picture differs: %v", rest)
	}
	if res := a.mustAnswer(t, a.master, e, asked.GetId(), useAnswer(1)); !res.GetResult().GetShield().GetStopped() {
		t.Errorf("the answer's result = %v, want the hit stopped by the Shield", res.GetResult())
	}
}

// A creature carried out of a web into a Moonbeam: the area catches it, and the save the web asked, the last the held turn waited
// for, goes with it, so the turn passes to Toren, whom Heroism gives temporary hit points. The undo takes these back too.
func TestUndoPassedTurn_ACharactersPointsGoBackAfterAnAreasCatch(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
	})
	c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(14, 7), nil)
	c.toStartOf(t, "Pensantus")
	c.h.roller.queue(1) // the goblin fails
	c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil)
	c.toStartOf(t, "Goblin")
	c.startSave(t, c.master)
	c.emptyTheDice()
	e := c.get(t, c.master)
	c.mustAddEffect(t, e, heroismKey, []string{"Toren"}, withCaster(t, c.armed, "Brisa"))
	c.execSQL(t, `UPDATE combatants SET turn_state = 'ended' WHERE encounter_id = $1 AND turn_state = 'acting'`, e.GetId())
	newUndoWatch(t, c.armed).run(t, "the move that passes the turn", nil, func() {
		c.h.roller.queue(20, 1, 1)
		c.mustMove(t, c.master, "Goblin", 14, 7)
		c.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended' AND payload->'after_save' = 'true'`)
		c.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'spell_zone_triggered'`)
		if got := c.vitals(t, c.toren).GetHitPointsTemporary(); got == 0 {
			t.Fatal("Heroism gave Toren no temporary hit points: the case is not the one under test")
		}
	})
}
