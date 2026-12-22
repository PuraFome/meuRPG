package play

import "testing"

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
	if _, err := h.f.answerHeldRoll(t, h.f.master, id, dieAnswer(false)); err != nil {
		t.Errorf("the master's answer error = %v, want it accepted", err)
	}
}
