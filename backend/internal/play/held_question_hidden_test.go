package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A question of a creature the master rolls is the master's to answer, hidden or not: another change of the combat leaves it
// open (RN-31).
func TestTheQuestionOfAHiddenCreaturesAnswerStaysForTheMaster(t *testing.T) {
	t.Parallel()
	f := newHalflingFavorFight(t)
	c := &cx{armed: f.armed, e: f.e}
	started, err := c.grapple(t, c.master, "Toren", "Goblin", 10)
	if err != nil {
		t.Fatalf("the grapple error = %v", err)
	}
	if _, err := f.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: true,
	})); err != nil {
		t.Fatalf("SetCombatantHidden() error = %v", err)
	}
	f.giveCombatantDie(t, "Goblin", f.e)
	f.h.roller.queue(3)
	res, err := c.respond(t, c.master, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 3)
	if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the Goblin's answer = %v, %v; want the question", res, err)
	}
	id := res.GetHeldRollOffer().GetHoldId()
	f.setConditions(t, f.e, "Pensantus", "condition:prone")
	if !favorPartyOf(t, f.armed).holdExists(t, id) {
		t.Fatal("the Goblin's question is gone after another change of the combat")
	}
	if _, err := f.answerHeldRoll(t, f.master, id, dieAnswer(false)); err != nil {
		t.Errorf("the master's answer error = %v, want it accepted", err)
	}
}
