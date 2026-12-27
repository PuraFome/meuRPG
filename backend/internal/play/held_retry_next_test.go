package play

import (
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// askedAgain answers a question twice under one key and checks both answers carry the same next question.
func (a *armed) askedAgain(t *testing.T, holdID string, edit func(*playv1.AnswerHeldRollRequest)) *playv1.HeldRollOffer {
	t.Helper()
	key := newKey()
	first, err := a.answerHeldRollKey(t, a.caio, holdID, key, edit)
	if err != nil || first.GetNext() == nil {
		t.Fatalf("the answer = %v, %v; want the next question", first, err)
	}
	again, err := a.answerHeldRollKey(t, a.caio, holdID, key, edit)
	if err != nil || again.GetNext() == nil {
		t.Fatalf("the answer again = %v, %v; want the same question", again, err)
	}
	f, g := first.GetNext(), again.GetNext()
	if g.GetHoldId() != f.GetHoldId() || !proto.Equal(g.GetD20(), f.GetD20()) || !proto.Equal(g.GetStrokeOfLuck(), f.GetStrokeOfLuck()) ||
		!proto.Equal(g.GetIndomitable(), f.GetIndomitable()) {
		t.Errorf("the answer again asks %v, want %v", g, f)
	}
	return g
}

// The Lucky answer that asked Stroke of Luck's question, again: the question is read, and the use is not spent.
func TestTheLuckyAnswerAgainReadsTheStrokeOfLuckQuestionItAsked(t *testing.T) {
	t.Parallel()
	a := strokeTable(t, "race:halfling", 20)
	e := a.strokeFight(t)
	res, err := a.attack(t, a.caio, e, "Pipo", rapier, "Goblin", d20(1))
	if err != nil || res.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("RollAttack(1) = %v, %v; want Lucky's question first", res, err)
	}
	next := a.askedAgain(t, res.GetHeldRollOffer().GetHoldId(), luckyAnswer(1))
	wantStroke(t, "the next question", next, playv1.HeldRollKind_HELD_ROLL_KIND_WEAPON_ATTACK, true)
	if used := a.strokeUsed(t); used != 0 {
		t.Errorf("stroke_of_luck used = %d, want 0 before the answer", used)
	}
	if _, err := a.answerHeldRoll(t, a.caio, next.GetHoldId(), strokeAnswer(true)); err != nil {
		t.Fatalf("Stroke of Luck's answer error = %v", err)
	}
	if used := a.strokeUsed(t); used != 1 {
		t.Errorf("stroke_of_luck used = %d, want 1", used)
	}
}

// The die's answer that asked Stroke of Luck's question, again: the question is read, and nothing is spent twice.
func TestTheDieAnswerAgainReadsTheStrokeOfLuckQuestionItAsked(t *testing.T) {
	t.Parallel()
	a := strokeTable(t, "", 20)
	e := a.strokeFight(t)
	a.giveCombatantDie(t, "Pipo", e)
	res, err := a.attack(t, a.caio, e, "Pipo", rapier, "Goblin", d20(1))
	if err != nil || res.GetHeldRollOffer().GetDie() == nil {
		t.Fatalf("RollAttack(1) = %v, %v; want the die's question first", res, err)
	}
	a.h.roller.queue(3)
	next := a.askedAgain(t, res.GetHeldRollOffer().GetHoldId(), dieAnswer(true))
	wantStroke(t, "the next question", next, playv1.HeldRollKind_HELD_ROLL_KIND_WEAPON_ATTACK, true)
	if byLabel(t, a.get(t, a.master), "Pipo").GetInspirationDie() != nil {
		t.Error("Pipo still holds the die after using it")
	}
	if used := a.strokeUsed(t); used != 0 {
		t.Errorf("stroke_of_luck used = %d, want 0 before the answer", used)
	}
}

// The Lucky answer that asked Indomitable's question, again: the question is read, and the use is not spent.
func TestTheLuckyAnswerAgainReadsTheIndomitableQuestionItAsked(t *testing.T) {
	t.Parallel()
	a, e, w := indomitableTable(t, "race:halfling")
	res, err := a.rollEffectSave(t, a.caio, e, w.GetId(), effectSaveFace(1))
	if err != nil || res.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("RollEffectSave(1) = %v, %v; want Lucky's question first", res, err)
	}
	next := a.askedAgain(t, res.GetHeldRollOffer().GetHoldId(), luckyAnswer(8))
	if !next.GetIndomitable().GetFailed() {
		t.Fatalf("the next question = %v; want Indomitable's, about a failed save", next)
	}
	if used := a.indomitableUsed(t); used != 0 {
		t.Errorf("indomitable used = %d, want 0 before the answer", used)
	}
	if _, err := a.answerHeldRoll(t, a.caio, next.GetHoldId(), indomitableAnswer(true, 16)); err != nil {
		t.Fatalf("Indomitable's answer error = %v", err)
	}
	if used := a.indomitableUsed(t); used != 1 {
		t.Errorf("indomitable used = %d, want 1", used)
	}
}

// The die's answer that asked Indomitable's question, again: the question is read, and nothing is spent twice.
func TestTheDieAnswerAgainReadsTheIndomitableQuestionItAsked(t *testing.T) {
	t.Parallel()
	a, e, w := indomitableTable(t, "")
	a.giveCombatantDie(t, "Toren", e)
	res, err := a.rollEffectSave(t, a.caio, e, w.GetId(), effectSaveFace(5))
	if err != nil || res.GetHeldRollOffer().GetDie() == nil {
		t.Fatalf("RollEffectSave(5) = %v, %v; want the die's question", res, err)
	}
	a.h.roller.queue(4)
	next := a.askedAgain(t, res.GetHeldRollOffer().GetHoldId(), dieAnswer(true))
	if !next.GetIndomitable().GetFailed() || next.GetD20().GetTotal() != 9 {
		t.Fatalf("the next question = %v; want Indomitable's about the 9", next)
	}
	if byLabel(t, a.get(t, a.master), "Toren").GetInspirationDie() != nil {
		t.Error("Toren still holds the die after using it")
	}
	if used := a.indomitableUsed(t); used != 0 {
		t.Errorf("indomitable used = %d, want 0 before the answer", used)
	}
}
