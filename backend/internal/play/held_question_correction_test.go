package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's correction of a character's vitals to 0 hit points is a change of the combat too (RN-02, RN-31): an opportunity offer
// and a reaction window the character can no longer take end, with their questions, and the master alone moves the fight on.

// wantOfferOver says no offer waits, the skip answers as for an offer that is over, and the master passes the turn.
func (table *offerStrikeTable) wantOfferOver(t *testing.T) {
	t.Helper()
	if n := table.countOf(t, `SELECT count(*) FROM opportunity_offers WHERE state = 'pending'`); n != 0 {
		t.Errorf("%d offer(s) still pending", n)
	}
	_, err := table.master.combat.SkipOpportunity(t.Context(), connect.NewRequest(&playv1.SkipOpportunityRequest{
		CampaignId: table.campaignID, EncounterId: table.e.GetId(), OpportunityOfferId: table.offerID, IdempotencyKey: newKey(),
	}))
	wantCode(t, "the skip of an offer that is over", err, connect.CodeAborted)
	wantMasterPassesTheTurn(t, table.armed, table.e)
}

func TestACorrectionToZeroHitPointsEndsTheOfferAndTheQuestionOfItsAttack(t *testing.T) {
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
			table.correct(t, table.toren, hpIs(0))
			wantEndedOnce(t, party, holdID, true)
			table.wantOfferOver(t)
		})
	}
}

func TestACorrectionToZeroHitPointsEndsAnOfferNotAnsweredYet(t *testing.T) {
	t.Parallel()
	table := newOfferStrikeTable(t, "")
	table.correct(t, table.toren, hpIs(0))
	table.wantOfferOver(t)
}

func TestACorrectionToZeroHitPointsClosesTheReactionWindowOfTheCharacter(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFightNPCFirst(t)
	a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Pensantus", d20(9))
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_SHIELD) == nil {
		t.Fatal("Pensantus has no Shield window")
	}
	a.correct(t, a.pens, hpIs(0))
	if w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_SHIELD); w != nil {
		t.Errorf("the Shield window of a character at 0 hit points is still open: %v", w)
	}
	wantMasterPassesTheTurn(t, a, e)
}
