package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An opportunity offer whose attack waits (RN-31; SRD 5.1, "Reactions" and "Opportunity Attacks"): the reaction is being made, so the
// offer is not passed over, declined, withdrawn or attacked again, and the mover's turn does not end, until the roll is answered. The
// master alone, with no player connected, can always answer it and move the fight on. An offer nobody can take any more takes the
// question with it, and the Inspiration the roll spent goes back.

// strikeWait is what the attack of the offer waits for.
type strikeWait struct {
	name string
	// foe is the creature that holds the attack with a window, "" for a question of the roller's own.
	foe string
	// ask makes the attack on the offer as Pipo's player.
	ask func(t *testing.T, table *offerStrikeTable)
	// answer ends the wait as u.
	answer func(t *testing.T, table *offerStrikeTable, u *user)
}

// askHeldRoll attacks on the offer with a typed face and checks a question waits for Pipo.
func (table *offerStrikeTable) askHeldRoll(t *testing.T, face int32) {
	t.Helper()
	if _, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, "Goblin", table.offerID, d20(face)); err != nil {
		t.Fatalf("the offer's attack error = %v", err)
	}
	if n := len(table.listHeldRolls(t, table.caio)); n != 1 {
		t.Fatalf("Pipo's questions = %d, want one", n)
	}
}

// answerQuestion answers Pipo's question as u. The master answers after the player's first seconds.
func (table *offerStrikeTable) answerQuestion(t *testing.T, u *user, edit func(*playv1.AnswerHeldRollRequest)) {
	t.Helper()
	offers := table.listHeldRolls(t, table.caio)
	if len(offers) != 1 {
		t.Fatalf("Pipo's questions = %v, want one", offers)
	}
	if u == table.master {
		table.h.afterThePlayersChance()
	}
	if _, err := table.answerHeldRoll(t, u, offers[0].GetHoldId(), edit); err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
}

var strikeWaits = []strikeWait{
	// A halfling's 1: rolled again to a 15.
	{
		name: "Lucky",
		ask:  func(t *testing.T, table *offerStrikeTable) { t.Helper(); table.askHeldRoll(t, 1) },
		answer: func(t *testing.T, table *offerStrikeTable, u *user) {
			t.Helper()
			table.answerQuestion(t, u, luckyAnswer(15))
		},
	},
	{
		name: "a Bardic die",
		ask: func(t *testing.T, table *offerStrikeTable) {
			t.Helper()
			table.giveCombatantDie(t, "Pipo", table.e)
			table.askHeldRoll(t, 10)
		},
		answer: func(t *testing.T, table *offerStrikeTable, u *user) {
			t.Helper()
			table.answerQuestion(t, u, dieAnswer(false))
		},
	},
	{
		name: "a reaction window", foe: "Bardo",
		ask: func(t *testing.T, table *offerStrikeTable) { t.Helper(); table.holdTheStrike(t) },
		answer: func(t *testing.T, table *offerStrikeTable, _ *user) {
			t.Helper()
			table.mustAnswer(t, table.master, table.e, table.reactorWindow(t).GetId(), passAnswer)
		},
	},
}

// strikeRefusal is a call the waiting attack refuses. u is who makes it; a call of the master's alone ignores it.
type strikeRefusal struct {
	name string
	call func(t *testing.T, table *offerStrikeTable, u *user) error
}

var strikeRefusals = []strikeRefusal{
	{"the master skips the offer", func(t *testing.T, table *offerStrikeTable, _ *user) error {
		t.Helper()
		_, err := table.master.combat.SkipOpportunity(t.Context(), connect.NewRequest(&playv1.SkipOpportunityRequest{
			CampaignId: table.campaignID, EncounterId: table.e.GetId(), OpportunityOfferId: table.offerID, IdempotencyKey: newKey(),
		}))
		return err
	}},
	{"the offer is declined", func(t *testing.T, table *offerStrikeTable, u *user) error {
		t.Helper()
		_, err := u.combat.DeclineOpportunity(t.Context(), connect.NewRequest(&playv1.DeclineOpportunityRequest{
			CampaignId: table.campaignID, EncounterId: table.e.GetId(), OpportunityOfferId: table.offerID, IdempotencyKey: newKey(),
		}))
		return err
	}},
	{"the master ends the mover's turn", func(t *testing.T, table *offerStrikeTable, _ *user) error {
		t.Helper()
		_, err := table.endTurn(t, table.master, table.e, false)
		return err
	}},
	{"the master withdraws the offer", func(t *testing.T, table *offerStrikeTable, _ *user) error {
		t.Helper()
		return table.withdraw(t, table.master, table.e, table.offerID)
	}},
	{"a second attack on the offer", func(t *testing.T, table *offerStrikeTable, u *user) error {
		t.Helper()
		_, err := table.strikeOffer(t, u, table.e, "Pipo", battleaxe, "Goblin", table.offerID, d20(15))
		return err
	}},
}

// wantStillWaiting checks the wait is as it was: the question (or the window and its held action) is there.
func (table *offerStrikeTable) wantStillWaiting(t *testing.T, w strikeWait) {
	t.Helper()
	if w.foe == "" {
		if n := len(table.listHeldRolls(t, table.caio)); n != 1 {
			t.Errorf("Pipo's questions after the refusal = %d, want the one", n)
		}
		return
	}
	if n := table.countOf(t, `SELECT count(*) FROM reaction_holds WHERE state = 'held'`); n != 1 {
		t.Errorf("%d held action(s) after the refusal, want the one", n)
	}
}

// refuseThenAnswer makes the wait, checks u's call is refused and changes nothing, and answers it as answerer.
func refuseThenAnswer(t *testing.T, w strikeWait, r strikeRefusal, caller, answerer func(*offerStrikeTable) *user) *offerStrikeTable {
	t.Helper()
	table := newOfferStrikeTable(t, w.foe)
	w.ask(t, table)
	err := r.call(t, table, caller(table))
	wantBlockedBy(t, r.name, err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING)
	table.wantStillWaiting(t, w)
	w.answer(t, table, answerer(table))
	table.wantTheStrikeLanded(t)
	return table
}

func TestAnOfferWhoseAttackWaitsRefusesEveryOtherAnswer(t *testing.T) {
	t.Parallel()
	player := func(table *offerStrikeTable) *user { return table.caio }
	for _, w := range strikeWaits {
		for _, r := range strikeRefusals {
			t.Run(w.name+", "+r.name, func(t *testing.T) {
				t.Parallel()
				refuseThenAnswer(t, w, r, player, player)
			})
		}
	}
}

// With no player connected the master's own answer, to the question or to the window, ends every refusal, and he passes the turn.
func TestTheMasterAloneAnswersTheWaitingAttackAndPassesTheTurn(t *testing.T) {
	t.Parallel()
	master := func(table *offerStrikeTable) *user { return table.master }
	for _, w := range strikeWaits {
		for _, r := range strikeRefusals {
			t.Run(w.name+", "+r.name, func(t *testing.T) {
				t.Parallel()
				table := refuseThenAnswer(t, w, r, master, master)
				e, err := table.endTurn(t, table.master, table.e, true)
				if err != nil {
					t.Fatalf("the master's EndTurn() after the answer error = %v", err)
				}
				if got := e.GetCurrentCombatantId(); got == table.id(t, "Goblin") {
					t.Errorf("the turn is still the Goblin's, want it passed")
				}
			})
		}
	}
}

// The mover falls to 0 hit points while the roll waits: nobody can take the offer, so the question goes, the Inspiration it spent is
// back once and Pipo's next roll is accepted.
func TestAQuestionOfAnOfferNobodyCanTakeGoesAndGivesTheInspirationBack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		die   bool
		faces []int // the two d20s of the advantage the Inspiration gives
	}{
		{"Lucky", false, []int{1, 1}},
		{"a Bardic die", true, []int{10, 12}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			table := newOfferStrikeTable(t, "")
			party, holdID := table.spendInspirationOnTheStrike(t, tc.die, tc.faces)
			if _, err := table.adjustHP(t, table.e, "Goblin", damageHP(100)); err != nil {
				t.Fatalf("AdjustCombatantHitPoints(Goblin) error = %v", err)
			}
			wantQuestionOver(t, party, holdID, true)
			nobodyHasQuestions(t, table.armed)
			check := table.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{table.toren.GetId()} })
			if _, err := table.rollGroup(t, table.caio, check.GetId(), 9); err != nil {
				t.Errorf("Pipo's next roll error = %v, want it accepted", err)
			}
		})
	}
}

// The master hides the mover while the roll waits: the refused answer ends the question and gives the Inspiration back once. The offer
// waits with nothing held, so the master passes it and ends the turn.
func TestAnOffersQuestionEndsWhenItsAnswerDoesNotFindTheMover(t *testing.T) {
	t.Parallel()
	table := newOfferStrikeTable(t, "")
	party, holdID := table.spendInspirationOnTheStrike(t, false, []int{1, 1})
	table.setGoblinHidden(t, table.e, true)
	_, err := table.answerHeldRoll(t, table.caio, holdID, luckyAnswer(15))
	wantCode(t, "the answer for a mover that is not shown", err, connect.CodeNotFound)
	wantEndedOnce(t, party, holdID, true)
	if _, err := table.master.combat.SkipOpportunity(t.Context(), connect.NewRequest(&playv1.SkipOpportunityRequest{
		CampaignId: table.campaignID, EncounterId: table.e.GetId(), OpportunityOfferId: table.offerID, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("SkipOpportunity() after the refused answer error = %v", err)
	}
	wantMasterPassesTheTurn(t, table.armed, table.e)
	wantEndedOnce(t, party, holdID, true)
}

// spendInspirationOnTheStrike gives Pipo the Inspiration (and, with die, a Bardic die) and attacks on the offer spending it, with the
// two d20s scripted. It returns the party and the question that waits with the Inspiration spent.
func (table *offerStrikeTable) spendInspirationOnTheStrike(t *testing.T, die bool, d20s []int) (*favorParty, string) {
	t.Helper()
	party := favorPartyOf(t, table.armed)
	if err := party.grant(table.toren.GetId()); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	if die {
		table.giveCombatantDie(t, "Pipo", table.e)
	}
	table.h.roller.queue(d20s...)
	if _, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, "Goblin", table.offerID, func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.SpendFavor = true
	}); err != nil {
		t.Fatalf("the offer's attack error = %v", err)
	}
	offers := table.listHeldRolls(t, table.caio)
	if len(offers) != 1 || party.rows(t) != 0 {
		t.Fatalf("Pipo's questions = %v with %d Inspiration row(s), want one with it spent", offers, party.rows(t))
	}
	return party, offers[0].GetHoldId()
}
