package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The hits that leave the mark and what takes it away (#868). These tests need the database.

func TestAMarkOfAHitThatWaitsForShieldLandsOnlyWhenTheHitGoesOn(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name   string
		face   int32
		answer func(*playv1.AnswerReactionRequest)
		lands  int
		used   bool
	}{
		{"Shield stops the hit", 8, useAnswer(1), 0, true},
		{"Shield passed", 8, passAnswer, 1, false},
		{"Shield used and the hit still lands", 15, useAnswer(1), 1, true},
	} {
		a, e := monsterFightOn(t, markParty(t, 5), mageKey, "Mago")
		a.mustAttack(t, a.caio, e, "Toren", markRow, "Mago", d20(tt.face))
		w := a.shieldWindow(t)
		a.wantEffects(t, e, tt.name+", while the window waits", "Mago", emberKey, 0)
		a.mustAnswer(t, a.master, e, w.GetId(), tt.answer)
		a.wantEffects(t, e, tt.name, "Mago", emberKey, tt.lands)
		if tt.used { // after a passed Shield there is nothing to undo yet, as for a plain dagger
			a.undoLast(t, e)
			a.wantEffects(t, e, tt.name+", after the undo", "Mago", emberKey, 0)
			a.shieldWindow(t)
		}
	}
}

func TestAShieldOnALaterHitTakesTheMarkAndItsUndoGivesItBack(t *testing.T) {
	t.Parallel()
	a, e := monsterFightOn(t, markParty(t, 5), mageKey, "Mago")
	a.mustAttack(t, a.caio, e, "Toren", markRow, "Mago", d20(8))
	a.mustAnswer(t, a.master, e, a.shieldWindow(t).GetId(), passAnswer)
	a.wantEffects(t, e, "after the first hit", "Mago", emberKey, 1)

	a.execSQL(t, `UPDATE combatants SET action_used = false, attacks_made = 0 WHERE id = $1`, a.id(t, "Toren"))
	a.mustAttack(t, a.caio, e, "Toren", markRow, "Mago", d20(8))
	a.mustAnswer(t, a.master, e, a.shieldWindow(t).GetId(), useAnswer(1))
	a.wantEffects(t, e, "after Shield stops both hits", "Mago", emberKey, 0)
	a.undoLast(t, e)
	a.wantEffects(t, e, "after the undo of the Shield", "Mago", emberKey, 1)
}

func TestTheUndoOfTheAttackTakesTheMark(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	e := a.startInOrder(t, a.markPlan(goblinThenBrisa))
	a.mustAttack(t, a.caio, e, "Toren", markRow, "Goblin", d20(15))
	a.wantEffects(t, e, "after the hit", "Goblin", emberKey, 1)
	a.undoLast(t, e)
	a.wantEffects(t, e, "after the undo", "Goblin", emberKey, 0)
}

func TestACantripThatGivesNothingAtTheLevelLeavesNoMark(t *testing.T) {
	t.Parallel()
	a := markParty(t, 1) // level 2: the cantrip's dice start at 5
	e := a.startInOrder(t, a.markPlan(goblinThenBrisa))
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	a.wantEffects(t, e, "after the hit", "Goblin", emberKey, 0)
	e = a.passTo(t, e, "Goblin")
	a.moveTo(t, e, "Goblin", 5, 3)
	a.wantWaiting(t, a.master, e, "Toren", "after the move", 0)
}

func TestASecondHitRenewsTheMarkAndTwoCastersEachFireTheirOwn(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	e := a.start(t, a.markPlan(map[string]int32{"Toren": 19, "Brisa": 18, "Pensantus": 1}))
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	first := a.effectsOf(t, e, "Goblin", emberKey)
	a.execSQL(t, `UPDATE combatants SET action_used = false, attacks_made = 0 WHERE id = $1`, a.id(t, "Toren"))
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	again := a.effectsOf(t, e, "Goblin", emberKey)
	if len(first) != 1 || len(again) != 1 || first[0].GetId() == again[0].GetId() {
		t.Fatalf("the marks after one hit and after two = %v and %v, want one, renewed", first, again)
	}

	e = a.passTo(t, e, "Brisa")
	a.markHit(t, a.bia, e, "Brisa", "Goblin")
	a.wantEffects(t, e, "after both casters", "Goblin", emberKey, 2)
	e = a.passTo(t, e, "Goblin")
	a.moveTo(t, e, "Goblin", 5, 3)
	a.wantEffects(t, e, "after the move", "Goblin", emberKey, 0)
	a.wantWaiting(t, a.caio, e, "Toren", "after the move", 1)
	a.wantWaiting(t, a.bia, e, "Brisa", "after the move", 1)
}

func TestTheMarkEndsAtTheStartOfTheCastersNextTurn(t *testing.T) {
	t.Parallel()
	a := markParty(t, 5)
	e := a.startInOrder(t, a.markPlan(goblinThenBrisa))
	a.markHit(t, a.caio, e, "Toren", "Goblin")
	e = a.passTo(t, e, "Brisa")
	a.wantEffects(t, e, "before the caster's turn", "Goblin", emberKey, 1)
	e = a.passTo(t, e, "Toren")
	a.wantEffects(t, e, "on the caster's next turn", "Goblin", emberKey, 0)
}
