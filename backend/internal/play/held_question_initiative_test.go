package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What the initiative was asked for ends when the combat begins (RN-31; SRD 5.1, "Initiative"): the question of an initiative the
// master corrects and never answers goes with the begin, and the character rolls as usual in the fight.

func TestAnInitiativeStillAskedWhenTheCombatBeginsEndsAndDoesNotRefuseTheNextRoll(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		die  bool
		face int32
	}{
		{"Lucky", false, 1},
		{"a Bardic die", true, 9},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e, id := askedInitiativeCorrection(t, tc.die, tc.face)
			party := favorPartyOf(t, a)
			begun, err := a.master.combat.BeginCombat(t.Context(), connect.NewRequest(&playv1.BeginCombatRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(),
			}))
			if err != nil {
				t.Fatalf("BeginCombat() error = %v", err)
			}
			wantEndedOnce(t, party, id, false)
			attack, err := a.attack(t, a.caio, begun.Msg.GetEncounter(), "Toren", battleaxe, "Goblin", d20(10))
			if err != nil {
				t.Fatalf("Toren's attack after the begin error = %v, want it accepted", err)
			}
			if got := attack.GetHeldRollOffer().GetHoldId(); got == id {
				t.Errorf("the attack answers with the initiative's question %s", got)
			}
		})
	}
}

// askedInitiativeCorrection is a combat in SETUP with every initiative set, in which the master corrects the halfling Toren's with a
// face that asks a question. It returns the table and the hold.
func askedInitiativeCorrection(t *testing.T, die bool, face int32) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newCastersOf(t, 3, "race:halfling")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3}, setup: true,
		players: map[string]int32{"Toren": 18, "Pensantus": 8, "Brisa": 9},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	if die {
		giveDieByRow(t, a.h, a.campaignID, a.toren.GetId())
	}
	res, err := a.submitInitiative(t, a.master, e, "Toren", face)
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" {
		t.Fatalf("the master's correction = %v, %v; want the question", res, err)
	}
	return a, e, id
}
