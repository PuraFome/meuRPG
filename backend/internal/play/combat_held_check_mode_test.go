package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A held check's answer settles on the mode the roll was held with: the circumstance that gave disadvantage may end while the
// question waits, and the two dice, the mode and the die that counts stay the ones the roll was made with.
func TestAHeldChecksAnswerSettlesOnTheModeItWasHeldWith(t *testing.T) {
	t.Parallel()
	for _, p := range pipoChecks {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			heldWithDisadvantage(t, p)
		})
	}
}

// heldWithDisadvantage rolls the check of a poisoned Pipo, ends the poison while the die's question waits, keeps the die and
// checks the roll.
func heldWithDisadvantage(t *testing.T, p checkPath) {
	t.Helper()
	cc := pipoAgainstBardo(t)
	cc.c.giveCombatantDie(t, "Pipo", cc.c.e)
	cc.c.setConditions(t, cc.c.e, "Pipo", "condition:poisoned")
	p.send(t, cc, 15)
	cc.c.h.roller.queue(5)
	w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for %s", p.name)
	}
	cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(cutDie))
	offers := cc.c.listHeldRolls(t, cc.asker)
	if len(offers) != 1 {
		t.Fatalf("the roller's questions = %v, want one", offers)
	}
	cc.c.setConditions(t, cc.c.e, "Pipo")
	if _, err := cc.c.answerHeldRoll(t, cc.asker, offers[0].GetHoldId(), dieAnswer(false)); err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
	roll := p.read(t, cc)
	if !slices.Equal(roll.GetFaces(), []int32{15, 5}) || roll.GetMode() != playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE {
		t.Errorf("faces %v with mode %v, want 15 and 5 with disadvantage", roll.GetFaces(), roll.GetMode())
	}
	if want := 5 + roll.GetModifier() - cutDie; roll.GetTotal() != want {
		t.Errorf("total = %d, want 5 + %d - %d = %d", roll.GetTotal(), roll.GetModifier(), cutDie, want)
	}
}

// Lucky's new d20 is counted by the mode the roll was held with: with disadvantage held, an 18 loses to the 15 beside it,
// though the poison that gave the disadvantage is gone by the answer.
func TestAHeldChecksLuckyAnswerCountsByTheModeItWasHeldWith(t *testing.T) {
	t.Parallel()
	for _, p := range pipoChecks {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			cc := pipoAgainstBardo(t)
			cc.c.setConditions(t, cc.c.e, "Pipo", "condition:poisoned")
			roll := luckyAfterACut(t, cc, p, 15, func() { cc.c.setConditions(t, cc.c.e, "Pipo") }, 18)
			wantCheck(t, roll, []int32{18, 15}, playv1.RollModeKind_ROLL_MODE_KIND_DISADVANTAGE, 15)
		})
	}
}

// Two 1s rolled with advantage say nothing about the mode; the advantage of the roll ends (the poison cancels the Help), and
// Lucky's 15 still counts.
func TestAHeldCheckOfTwoOnesCountsTheHigherOfLuckysDie(t *testing.T) {
	t.Parallel()
	cc := pipoAgainstBardo(t)
	cc.c.advance(t, "Toren")
	helped(t)(cc.c.helpCheck(t, cc.c.ana, "Toren", "Pipo", "skill:athletics"))
	p := pipoChecks[1] // the contest he answers: the Help covers it until Toren's next turn
	roll := luckyAfterACut(t, cc, p, 1, func() { cc.c.setConditions(t, cc.c.e, "Pipo", "condition:poisoned") }, 15)
	wantCheck(t, roll, []int32{15, 1}, playv1.RollModeKind_ROLL_MODE_KIND_ADVANTAGE, 15)
}

// luckyAfterACut rolls p with a typed 1 and a second die the server rolls, has the bard cut it, changes the circumstances while
// Lucky's question waits and has Pipo roll the 1 again.
func luckyAfterACut(t *testing.T, cc *cutCheck, p checkPath, second int, change func(), rerolled int32) *playv1.CheckRoll {
	t.Helper()
	p.send(t, cc, 1)
	cc.c.h.roller.queue(second)
	w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for %s", p.name)
	}
	cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(cutDie))
	offers := cc.c.listHeldRolls(t, cc.asker)
	if len(offers) != 1 {
		t.Fatalf("the roller's questions = %v, want one", offers)
	}
	change()
	if _, err := cc.c.answerHeldRoll(t, cc.asker, offers[0].GetHoldId(), luckyAnswer(rerolled)); err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
	return p.read(t, cc)
}

// wantCheck checks a cut check's dice, mode and total, counted on the die counted.
func wantCheck(t *testing.T, roll *playv1.CheckRoll, faces []int32, mode playv1.RollModeKind, counted int32) {
	t.Helper()
	if !slices.Equal(roll.GetFaces(), faces) || roll.GetMode() != mode {
		t.Errorf("faces %v with mode %v, want %v with %v", roll.GetFaces(), roll.GetMode(), faces, mode)
	}
	if want := counted + roll.GetModifier() - cutDie; roll.GetTotal() != want {
		t.Errorf("total = %d, want %d + %d - %d = %d", roll.GetTotal(), counted, roll.GetModifier(), cutDie, want)
	}
}
