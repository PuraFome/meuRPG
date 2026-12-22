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
		if p.name == "a contest he answers" {
			continue // the same road as the contest he starts
		}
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
