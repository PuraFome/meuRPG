package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who stands beside whom when a damage waits past its turn or past its creature, and when
// somebody comes into a running fight. These tests need the database (MEURPG_TEST_DATABASE_URL).

// A damage rolled and applied off its creature's turn that drops the target takes its pairs off, and the undo puts
// them back: on the turn it was made, and on the next one.
func TestBeside_AFallByADamageRolledOffItsTurnIsSaid(t *testing.T) {
	t.Parallel()
	for name, endFirst := range map[string]bool{"on the mover's turn": false, "on the next turn": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.theatreThree(t)
			a.mustBeside(t, e, "Toren", "Goblin")
			a.mustOffer(t, e, "Toren", "Goblin")
			id := a.hitByOffer(t, e, "Goblin")
			if endFirst {
				a.mustEndTurn(t, a.master, e)
			}
			a.mustDamage(t, a.master, e, id, typedDamage(3))
			a.applyAs(t, e, id, 200)
			a.wantBeside(t, "after the fall", map[string][]string{"Toren": nil, "Goblin": nil})
			if got, want := a.fallsSaid(t, a.id(t, "Toren")), []string{eventDamageApplied}; !slices.Equal(got, want) {
				t.Errorf("the events that say the fall = %v, want %v", got, want)
			}
			a.mustUndo(t, e)
			a.wantBeside(t, "after the undo", map[string][]string{"Toren": {"Goblin"}})
		})
	}
}

// applyAs is the master applying a rolled damage as the amount he says.
func (a *armed) applyAs(t *testing.T, e *playv1.Encounter, pendingID string, amount int32) {
	t.Helper()
	if _, err := a.master.combat.ApplyPendingDamage(t.Context(), connect.NewRequest(&playv1.ApplyPendingDamageRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), PendingDamageId: pendingID, IdempotencyKey: newKey(), Amount: &amount,
	})); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
}

// The damage of a creature that left the fight still says who it dropped.
func TestBeside_AFallByTheDamageOfACreatureThatLeftIsSaid(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{2},
		players:  map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12},
		reveal:   []string{"Goblin"}, theatre: true,
	}))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.mustBeside(t, e, "Toren", "Goblin")
	a.h.roller.queue(20, 20)
	id := a.mustAttackAsReaction(t, e, conjuredWolf, direWolfBite, "Toren").GetPendingDamage().GetId()
	if id == "" {
		t.Fatal("the bite left no damage waiting, want a hit")
	}
	a.letGo(t, e)
	a.mustDamage(t, a.master, e, id, typedDamage(10))
	a.applyAs(t, e, id, 200)
	a.wantBeside(t, "after the fall", map[string][]string{"Toren": nil, "Goblin": nil})
	if got := a.fallsSaid(t, a.id(t, "Toren")); len(got) != 1 {
		t.Errorf("the events that say the fall = %v, want one", got)
	}
}

// Who comes into a running fight stands beside nobody, before and after its initiative, and leaves the others'
// pairs as they were.
func TestBeside_ALateJoinerStandsBesideNobody(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateFight(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Toren": 18, "Pensantus": 3},
		reveal:  []string{"Goblin"}, theatre: true,
	})
	a.mustBeside(t, e, "Goblin", "Toren")
	want := map[string][]string{"Toren": {"Goblin"}, "Goblin": {"Toren"}, "Brisa": nil}
	a.mustJoinLate(t, e, a.bri)
	a.wantBeside(t, "after the joining", want)
	a.lateRoll(t, a.bia, "Brisa", 20)
	a.wantBeside(t, "after the roll", want)
}
