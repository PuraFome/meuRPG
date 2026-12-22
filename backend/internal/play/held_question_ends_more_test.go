package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An answer that closes a question of a combat is a change of the combat, and a mover that leaves the combat takes the questions of
// the attacks on it (RN-31).

// wantNoOfferedQuestion says the roller reads no question on any combatant of the combat.
func wantNoOfferedQuestion(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	for _, c := range e.GetCombatants() {
		if c.GetHeldRollOffer() != nil {
			t.Errorf("%s still shows the question %v", c.GetLabel(), c.GetHeldRollOffer())
		}
	}
}

// The refused answer drops the question and moves the combat's revision, once: sending it again moves nothing.
func TestARefusedAnswerThatClosesAQuestionMovesTheCombatsRevision(t *testing.T) {
	t.Parallel()
	table := newRiderStrikeTable(t, "")
	loss, q := riderLosses[1], riderQuestions[0] // off the mount: the question waits for the answer
	_, holdID := table.askOnTheRider(t, q)
	loss.lose(t, table)
	table.h.afterThePlayersChance()
	before := table.get(t, table.master).GetRevision()
	key := newKey()
	_, err := table.answerHeldRollKey(t, table.master, holdID, key, q.answer)
	loss.check(t, "the master's answer", err)
	after := table.get(t, table.master).GetRevision()
	if after <= before {
		t.Errorf("revision = %d after the refused answer, was %d; want it higher", after, before)
	}
	wantNoOfferedQuestion(t, table.get(t, table.caio))
	_, err = table.answerHeldRollKey(t, table.master, holdID, key, q.answer)
	wantCode(t, "the answer sent again", err, connect.CodeNotFound)
	if again := table.get(t, table.master).GetRevision(); again != after {
		t.Errorf("revision = %d after the second send, want %d", again, after)
	}
}

// A loss that ends the question by itself is a change of the combat: the revision moves with it.
func TestALossThatEndsAQuestionMovesTheCombatsRevision(t *testing.T) {
	t.Parallel()
	table := newRiderStrikeTable(t, "")
	party, holdID := table.askOnTheRider(t, riderQuestions[0])
	before := table.get(t, table.master).GetRevision()
	riderLosses[0].lose(t, table)
	if after := table.get(t, table.master).GetRevision(); after <= before {
		t.Errorf("revision = %d after the loss, was %d; want it higher", after, before)
	}
	wantQuestionOver(t, party, holdID, true)
	wantNoOfferedQuestion(t, table.get(t, table.caio))
}

// The mover's offers go with it when it is removed, and so does the question of the attack on one of them.
func TestRemovingTheMoverTakesTheQuestionOfTheAttackOnItsOffer(t *testing.T) {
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
			table.h.roller.queue(q.d20s...)
			holdID := table.spendOnTheOffer(t, party, "Goblin")
			key, goblin := newKey(), table.id(t, "Goblin") // the second send looks up no combatant: it is gone by then
			for range 2 {
				if _, err := table.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
					CampaignId: table.campaignID, EncounterId: table.e.GetId(), CombatantId: goblin, IdempotencyKey: key,
				})); err != nil {
					t.Fatalf("RemoveCombatant(Goblin) error = %v", err)
				}
			}
			wantQuestionOver(t, party, holdID, true)
			nobodyHasQuestions(t, table.armed)
		})
	}
}
