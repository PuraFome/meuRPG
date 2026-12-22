package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The question of the master's own roll of a save left to them is the master's to answer: another change of the combat leaves it
// open (RN-31).
func TestTheQuestionOfTheMastersRollOfAHandedSaveStays(t *testing.T) {
	t.Parallel()
	c := handedSaves[0]
	h := c.hold(t, true, false)
	w := h.f.windowOf(t, h.f.master, c.window)
	if w == nil {
		t.Fatal("the save's window is not open")
	}
	c.hand(t, h, w.GetId())
	res, err := h.f.resolveConcentration(t, h.f.master, h.f.e, w.GetId(), concentrationFace(3))
	if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the master's roll = %v, %v; want the question", res, err)
	}
	id := res.GetHeldRollOffer().GetHoldId()
	h.f.setConditions(t, h.f.e, "Goblin", "condition:prone")
	if !h.f.holdExists(t, id) {
		t.Fatal("the master's question is gone after another change of the combat")
	}
	h.f.h.afterThePlayersChance()
	if _, err := h.f.answerHeldRoll(t, h.f.master, id, dieAnswer(false)); err != nil {
		t.Errorf("the master's answer error = %v, want it accepted", err)
	}
}

// The same for the master's own roll of a contest's defense left to them, for which the contest's window asks nobody (RN-31).
func TestTheQuestionOfTheMastersRollOfADefenceLeftToHimStays(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{})
	c.advance(t, c.hob)
	a.giveCombatantDie(t, "Toren", c.e)
	c.h.roller.queue(10)
	id := c.mustStart(t, a.master, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.TargetId, r.Purpose = c.id(t, c.hob), c.id(t, "Toren"), playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE
	}).GetContest().GetId()
	if _, err := c.answerWith(t, a.caio, id, func(r *playv1.RespondContestRequest) { r.Roll, r.DeferToMaster = nil, true }); err != nil {
		t.Fatalf("RespondContest(leave to the master) error = %v", err)
	}
	c.h.roller.queue(5)
	res, err := c.answerWith(t, a.master, id, nil)
	if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the master's roll = %v, %v; want the question", res, err)
	}
	hold := res.GetHeldRollOffer().GetHoldId()
	a.correct(t, a.bri, hpIs(5))
	if n := a.countOf(t, `SELECT count(*) FROM inspiration_holds WHERE id = $1`, hold); n != 1 {
		t.Fatal("the master's question is gone after another change of the combat")
	}
	a.h.afterThePlayersChance()
	if _, err := a.answerHeldRoll(t, a.master, hold, dieAnswer(false)); err != nil {
		t.Errorf("the master's answer error = %v, want it accepted", err)
	}
}
