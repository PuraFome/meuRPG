package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A check rolled while the combat is being set up has no combatant and no round: it is not a roll of anybody's turn, so the end of
// a turn neither waits for its question nor drops it.
func TestAQuestionAskedDuringTheSetUpDoesNotHoldTheTurnAndStays(t *testing.T) {
	t.Parallel()
	for _, byMaster := range []bool{false, true} {
		t.Run(map[bool]string{false: "the player ends the turn", true: "the master ends the turn"}[byMaster], func(t *testing.T) {
			t.Parallel()
			a := newCastersOf(t, 3, "race:halfling")
			e := a.start(t, plan{
				npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3}, setup: true,
				players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
			})
			check := a.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{a.toren.GetId()} })
			a.h.roller.queue(1)
			asked, err := a.rollGroupWith(t, a.caio, check.GetId(), rollIn())
			id := asked.GetHeldRollOffer().GetHoldId()
			if err != nil || asked.GetHeldRollOffer().GetLucky() == nil {
				t.Fatalf("Toren's group check = %v, %v; want the Lucky question", asked, err)
			}
			if _, err := a.master.combat.BeginCombat(t.Context(), connect.NewRequest(&playv1.BeginCombatRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("BeginCombat() error = %v", err)
			}
			f := favorFightOf(t, a, e)
			u := map[bool]*user{false: a.caio, true: a.master}[byMaster]
			if err := f.endTurnOfToren(t, u, newKey()); err != nil {
				t.Fatalf("EndTurn() error = %v", err)
			}
			if !f.holdExists(t, id) {
				t.Error("the question of the setup's check was dropped with the turn")
			}
			if _, err := f.answerHeldRoll(t, a.caio, id, luckyAnswer(2)); err != nil {
				t.Errorf("the answer to the question error = %v", err)
			}
		})
	}
}
