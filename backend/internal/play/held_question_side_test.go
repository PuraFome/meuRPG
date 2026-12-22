package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An opportunity offer passed over because the master made the two sides the same is over (RN-31): the question of its attack ends
// with it, the Inspiration it spent comes back once and the master alone moves the fight on.

func TestAChangeOfSideThatPassesTheOfferOverEndsTheQuestionOfItsAttack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		die  bool
		d20s []int
	}{
		{"Lucky", false, []int{1, 1}},
		{"a Bardic die", true, []int{10, 12}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			table := newOfferStrikeTable(t, "")
			party, holdID := table.spendInspirationOnTheStrike(t, tc.die, tc.d20s)
			if _, err := table.master.combat.SetCombatantSide(t.Context(), connect.NewRequest(&playv1.SetCombatantSideRequest{
				CampaignId: table.campaignID, EncounterId: table.e.GetId(), CombatantId: table.id(t, "Goblin"), IdempotencyKey: newKey(),
				Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY,
			})); err != nil {
				t.Fatalf("SetCombatantSide(Goblin, party) error = %v", err)
			}
			wantEndedOnce(t, party, holdID, true)
			table.wantOfferOver(t)
		})
	}
}
