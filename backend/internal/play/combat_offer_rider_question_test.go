package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A question of an opportunity attack that can no longer be made on the target it names ends with the answer (RN-31; SRD 5.1,
// "Mounted Combat": the reactor may hit the mount or its rider). The offer stands: the mover may still be struck or passed over. An
// offer the undo of its move takes away takes the question with it.

const rider = "Capitão Goblin"

// newRiderStrikeTable is newOfferStrikeTable with a second goblin riding the mover (written in SQL, as sitOn does).
func newRiderStrikeTable(t *testing.T, foe string) *offerStrikeTable {
	t.Helper()
	fighter := &rulesv1.AbilityScores{Strength: 16, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10}
	var other *charactersv1.Character
	table := &offerStrikeTable{reactor: foe}
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Pipo", "class:fighter", "race:halfling", 2, fighter, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Orla", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		if foe == "Bardo" {
			other = loreBardEnemy(t, a)
		}
	})
	table.armed = a
	p := plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}, {CharacterId: a.capitao.GetId()}},
		npcRolls: []int{20, 2},
		players:  map[string]int32{"Pipo": 5, "Toren": 4, "Orla": 3},
		reveal:   []string{"Goblin", rider},
		at:       map[string][2]int32{"Goblin": {3, 3}, rider: {3, 2}, "Pipo": {4, 3}, "Toren": {10, 3}, "Orla": {8, 8}},
	}
	if other != nil {
		p.npcs = append([]*playv1.Participant{{CharacterId: other.GetId()}}, p.npcs...)
		p.npcRolls = []int{1, 20, 2}
		p.reveal = append(p.reveal, foe)
		p.at[foe] = [2]int32{3, 4}
	}
	table.e = a.passTo(t, a.start(t, p), "Goblin")
	a.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = m.grid_col, grid_row = m.grid_row FROM combatants m WHERE m.id = $1 AND combatants.id = $2`,
		a.id(t, "Goblin"), a.id(t, rider))
	table.offerID = a.mustOffer(t, table.e, "Goblin", "Pipo").GetOpportunityOfferId()
	return table
}

// riderLoss is what takes the rider away from the offer while the question waits.
type riderLoss struct {
	name  string
	lose  func(t *testing.T, table *offerStrikeTable)
	check func(t *testing.T, call string, err error)
	// ends says the loss itself ends the question, as the combat has no rider to strike: the answer finds none.
	ends bool
}

var riderLosses = []riderLoss{
	{
		name: "the rider is defeated",
		ends: true,
		lose: func(t *testing.T, table *offerStrikeTable) {
			t.Helper()
			if _, err := table.adjustHP(t, table.e, rider, damageHP(100)); err != nil {
				t.Fatalf("AdjustCombatantHitPoints(rider) error = %v", err)
			}
		},
		check: func(t *testing.T, call string, err error) {
			t.Helper()
			wantCode(t, call, err, connect.CodeNotFound)
		},
	},
	{
		name: "the rider is off the mount",
		lose: func(t *testing.T, table *offerStrikeTable) {
			t.Helper()
			table.execSQL(t, `UPDATE combatants SET mounted_on_id = NULL WHERE id = $1`, table.id(t, rider))
		},
		check: func(t *testing.T, call string, err error) {
			t.Helper()
			wantCode(t, call, err, connect.CodeInvalidArgument)
		},
	},
	{
		name: "the rider left the combat",
		ends: true,
		lose: func(t *testing.T, table *offerStrikeTable) {
			t.Helper()
			if _, err := table.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
				CampaignId: table.campaignID, EncounterId: table.e.GetId(), CombatantId: table.id(t, rider), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("RemoveCombatant(rider) error = %v", err)
			}
		},
		check: func(t *testing.T, call string, err error) {
			t.Helper()
			wantCode(t, call, err, connect.CodeNotFound)
		},
	},
}

// riderQuestion is a question of Pipo's attack on the rider, with the Inspiration spent, and the master's answer to it.
type riderQuestion struct {
	name   string
	die    bool
	d20s   []int
	answer func(*playv1.AnswerHeldRollRequest)
}

var riderQuestions = []riderQuestion{
	{"Lucky kept", false, []int{1, 1}, keepTheLuckyOne},
	{"a Bardic die not used", true, []int{10, 12}, dieAnswer(false)},
}

func keepTheLuckyOne(r *playv1.AnswerHeldRollRequest) {
	r.Answer = &playv1.AnswerHeldRollRequest_Lucky{Lucky: &playv1.LuckyAnswer{}}
}

// askOnTheRider gives Pipo the Inspiration (and the die of q) and attacks the rider on the offer, so that the question waits.
func (table *offerStrikeTable) askOnTheRider(t *testing.T, q riderQuestion) (*favorParty, string) {
	t.Helper()
	party := favorPartyOf(t, table.armed)
	if err := party.grant(table.toren.GetId()); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	if q.die {
		table.giveCombatantDie(t, "Pipo", table.e)
	}
	table.h.roller.queue(q.d20s...)
	return party, table.spendOnTheOffer(t, party, rider)
}

// spendOnTheOffer attacks target on the offer spending the Inspiration, and returns the question that waits.
func (table *offerStrikeTable) spendOnTheOffer(t *testing.T, party *favorParty, target string) string {
	t.Helper()
	if _, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, target, table.offerID, func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.SpendFavor = true
	}); err != nil {
		t.Fatalf("the offer's attack error = %v", err)
	}
	offers := table.listHeldRolls(t, table.caio)
	if len(offers) != 1 || party.rows(t) != 0 {
		t.Fatalf("Pipo's questions = %v with %d Inspiration row(s), want one with it spent", offers, party.rows(t))
	}
	return offers[0].GetHoldId()
}

// wantRiderQuestionDropped answers as the master, alone, and checks the refusal, that the question is gone with the Inspiration back
// once, and that sending the answer again changes nothing. A loss that ends the question by itself has done so before the answer.
func (table *offerStrikeTable) wantRiderQuestionDropped(t *testing.T, loss riderLoss, q riderQuestion, party *favorParty, holdID string) {
	t.Helper()
	if loss.ends {
		wantQuestionOver(t, party, holdID, true)
		nobodyHasQuestions(t, table.armed)
	}
	table.h.afterThePlayersChance()
	key := newKey()
	_, err := table.answerHeldRollKey(t, table.master, holdID, key, q.answer)
	loss.check(t, "the master's answer", err)
	wantQuestionOver(t, party, holdID, true)
	nobodyHasQuestions(t, table.armed)
	_, err = table.answerHeldRollKey(t, table.master, holdID, key, q.answer)
	wantCode(t, "the answer sent again", err, connect.CodeNotFound)
	if n := party.rows(t); n != 1 {
		t.Errorf("Inspiration rows after the second send = %d, want 1", n)
	}
}

// skipAndEndTheTurn passes the offer over and ends the mover's turn, as the master.
func (table *offerStrikeTable) skipAndEndTheTurn(t *testing.T) {
	t.Helper()
	table.skipOffers(t)
	e, err := table.endTurn(t, table.master, table.e, true)
	if err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	if e.GetCurrentCombatantId() == table.id(t, "Goblin") {
		t.Error("the turn is still the Goblin's, want it passed")
	}
}

func TestTheMastersAnswerDropsAQuestionOnARiderThatIsGone(t *testing.T) {
	t.Parallel()
	for _, loss := range riderLosses {
		for _, q := range riderQuestions {
			t.Run(loss.name+", "+q.name, func(t *testing.T) {
				t.Parallel()
				table := newRiderStrikeTable(t, "")
				party, holdID := table.askOnTheRider(t, q)
				loss.lose(t, table)
				table.wantRiderQuestionDropped(t, loss, q, party, holdID)
				table.skipAndEndTheTurn(t)
			})
		}
	}
}

// The offer outlives the question on the rider: the reactor may still strike the mover.
func TestTheMoverIsStillStruckAfterTheQuestionOnItsRiderDrops(t *testing.T) {
	t.Parallel()
	table := newRiderStrikeTable(t, "")
	party, holdID := table.askOnTheRider(t, riderQuestions[0])
	riderLosses[0].lose(t, table)
	table.wantRiderQuestionDropped(t, riderLosses[0], riderQuestions[0], party, holdID)
	if _, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, "Goblin", table.offerID, d20(15)); err != nil {
		t.Fatalf("the attack on the mover error = %v", err)
	}
	table.wantTheStrikeLanded(t)
}

// Held by a window instead, the last answer drops the attack on the rider that is gone.
func TestTheLastAnswerDropsAnAttackOnARiderThatIsGone(t *testing.T) {
	t.Parallel()
	for _, loss := range riderLosses {
		t.Run(loss.name, func(t *testing.T) {
			t.Parallel()
			table := newRiderStrikeTable(t, "Bardo")
			held, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, rider, table.offerID, d20(15))
			if err != nil || !held.GetRoll().GetHeldForReaction() {
				t.Fatalf("the offer's attack = %v, %v; want it held", held.GetRoll(), err)
			}
			w := table.reactorWindow(t)
			loss.lose(t, table)
			table.mustAnswer(t, table.master, table.e, w.GetId(), passAnswer)
			if n := table.countOf(t, `SELECT count(*) FROM reaction_holds WHERE state = 'dropped'`); n != 1 {
				t.Errorf("%d dropped hold(s), want one", n)
			}
			table.wantTheDroppedLineForTheMasterAlone(t)
			table.skipAndEndTheTurn(t)
		})
	}
}

// moveOfTheMover passes over the offer made by hand, walks the Goblin out of Pipo's reach and keeps the offer of that move.
func (table *offerStrikeTable) moveOfTheMover(t *testing.T) {
	t.Helper()
	table.skipOffers(t)
	if _, err := table.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: table.campaignID, EncounterId: table.e.GetId(), CombatantId: table.id(t, "Goblin"), IdempotencyKey: newKey(), Col: 1, Row: 3,
	})); err != nil {
		t.Fatalf("MoveCombatant(Goblin) error = %v", err)
	}
	offers := table.get(t, table.master).GetOpportunityOffers()
	if len(offers) != 1 {
		t.Fatalf("offers after the move = %v, want one", offers)
	}
	table.offerID = offers[0].GetId()
}

func TestTheUndoOfTheMoveTakesTheQuestionOfItsOffer(t *testing.T) {
	t.Parallel()
	for _, q := range riderQuestions {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			table := newOfferStrikeTable(t, "")
			party := favorPartyOf(t, table.armed)
			if err := party.grant(table.toren.GetId()); err != nil {
				t.Fatalf("GrantFavor() error = %v", err)
			}
			if q.die {
				table.giveCombatantDie(t, "Pipo", table.e)
			}
			table.moveOfTheMover(t)
			table.h.roller.queue(q.d20s...)
			holdID := table.spendOnTheOffer(t, party, "Goblin")
			table.undoLast(t, table.e)
			wantQuestionOver(t, party, holdID, true)
			nobodyHasQuestions(t, table.armed)
			check := table.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{table.toren.GetId()} })
			if _, err := table.rollGroup(t, table.caio, check.GetId(), 9); err != nil {
				t.Errorf("Pipo's next roll error = %v, want it accepted", err)
			}
		})
	}
}

// An offer id spelled another way is the same offer: its waiting attack refuses a second one.
func TestAnOfferIDSpelledInBracesIsTheSameOffer(t *testing.T) {
	t.Parallel()
	table := newOfferStrikeTable(t, "")
	plain := table.offerID
	table.offerID = "{" + plain + "}"
	table.askHeldRoll(t, 1)
	_, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, "Goblin", plain, d20(15))
	wantBlockedBy(t, "a second attack on the offer", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING)
}
