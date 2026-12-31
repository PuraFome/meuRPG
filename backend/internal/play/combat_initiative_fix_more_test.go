package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// More of the correction of an initiative in a running combat (#1668). These tests need the database.

// wantNotActed fails unless the dry run of a new total says the combatant has not acted and its next turn is in the next
// round.
func (a *armed) wantNotActed(t *testing.T, id string, total int32) {
	t.Helper()
	res, err := a.correction(t, a.master, id, func(r *playv1.CorrectInitiativeRequest) { r.Total, r.DryRun = &total, true })
	if err != nil {
		t.Fatalf("CorrectInitiative(dry run) error = %v", err)
	}
	if got := res.GetCorrection(); got.GetActed() || !got.GetFirstNextRound() {
		t.Errorf("the correction = %v, want acted false and first_next_round", got)
	}
}

// wantBefore fails unless the master's order has the combatant of id before the one on turn.
func (a *armed) wantBefore(t *testing.T, id string) {
	t.Helper()
	e := a.get(t, a.master)
	at := func(want string) int {
		return slices.IndexFunc(e.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == want })
	}
	if at(id) >= at(e.GetCurrentCombatantId()) {
		t.Fatalf("%v: the new one does not stand before the turn: the row checks nothing", labels(e))
	}
}

func TestCorrectInitiativeOfAMonsterAddedRoundsAgo(t *testing.T) {
	t.Parallel()
	a := lateBehindTheTurn(t)
	round := a.get(t, a.master).GetRound()
	id := a.addGoblin(t, 20)
	a.turnTo(t, round+2, "Pensantus")
	a.wantBefore(t, id)
	a.wantNotActed(t, id, 19)
}

func TestCorrectInitiativeOfACreatureSummonedThisRound(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	res, err := a.summonWolves(t, a.bia, e, 20)
	if err != nil {
		t.Fatalf("CastSpell(conjure animals) error = %v", err)
	}
	id := res.GetSummonedCombatantIds()[0]
	a.wantBefore(t, id)
	a.wantNotActed(t, id, 40)
}

func TestCorrectInitiativeOfADefeatedOneLeavesNoNotice(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Toren")
	a.fix(t, "Goblin", 13)
	goblin := byLabel(t, a.get(t, a.master), "Goblin")
	if !goblin.GetInitiativeCorrected() || goblin.GetFirstTurn() != playv1.FirstTurn_FIRST_TURN_THIS_ROUND {
		t.Fatalf("the Goblin = %v, want the notice and this round: the row checks nothing", goblin)
	}
	if _, err := a.adjustHP(t, a.get(t, a.master), "Goblin", damageHP(100)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	goblin = byLabel(t, a.get(t, a.master), "Goblin")
	if goblin.GetInitiativeCorrected() || goblin.GetFirstTurn() != playv1.FirstTurn_FIRST_TURN_UNSPECIFIED {
		t.Errorf("the defeated Goblin = %v, want no notice and no first turn", goblin)
	}
}

// The removal of the last of the order changes the round: a player's character, as TestCorrectInitiativeWaitingAndTheLastOfTheOrderLeaving
// does with an NPC.
func TestCorrectInitiativeWaitingAndTheLastCharacterOfTheOrderLeaving(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.capitao.GetId(), Hidden: new(false)}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{5, 9},
		players:  map[string]int32{"Toren": 19, "Brisa": 12, "Pensantus": 1},
		reveal:   []string{"Goblin"},
	})
	a.turnTo(t, 2, "Pensantus")
	a.fix(t, "Goblin", 2) // it acted: it waits
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: a.id(t, "Pensantus"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	a.wantOnTurn(t, "the round changed", 3, "Toren")
	if got := a.masterOrder(t); got != "Toren,Brisa,Capitão Goblin,Goblin" {
		t.Errorf("order = %s", got)
	}
	if total, _ := a.storedInitiative(t, a.id(t, "Goblin")); total != 2 {
		t.Errorf("the Goblin's stored total = %d, want 2", total)
	}
}
