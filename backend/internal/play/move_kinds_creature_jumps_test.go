package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A creature with a stat block reads its jump limits in the turn's options, as a character does, and is held to them by
// MoveCombatant and SpendMovement. These tests need the database (MEURPG_TEST_DATABASE_URL).

// wantJumps reads the turn's options of label as u and checks the four limits, in tenths of a foot.
func wantJumps(t *testing.T, a *armed, u *user, label string, longRunning, longStanding, highRunning, highStanding int32) {
	t.Helper()
	j := a.mustOptions(t, u, a.get(t, u), label).GetOptions().GetJumps()
	if j == nil {
		t.Fatalf("%s: the options have no jumps", label)
	}
	got := [4]int32{j.GetLongRunningDft(), j.GetLongStandingDft(), j.GetHighRunningDft(), j.GetHighStandingDft()}
	if want := [4]int32{longRunning, longStanding, highRunning, highStanding}; got != want {
		t.Errorf("%s jumps = %v, want %v", label, got, want)
	}
}

// A bestiary wolf (Strength 12): 12 ft and 4 ft with a running start, half standing.
func TestABestiaryCreatureReadsItsJumpLimits(t *testing.T) {
	t.Parallel()
	for name, theatre := range map[string]bool{"on a map": false, "without a map": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _, wolf := creatureFight(t, theatre, "monster:wolf", false)
			wantJumps(t, a, a.master, wolf, 120, 60, 40, 20)
		})
	}
}

// A basic sheet has no ability scores: no jumps, as before.
func TestABasicSheetReadsNoJumpLimits(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.theatreThree(t)
	if j := a.mustOptions(t, a.master, e, "Goblin").GetOptions().GetJumps(); j != nil {
		t.Errorf("the basic goblin's jumps = %v, want none", j)
	}
}

// familiarFight is a combat with Pensantus's owl familiar on turn.
func familiarFight(t *testing.T, theatre bool) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newSummoners(t)
	a.mustCastSummon(t, a.ana, a.pens, findFamiliar, nil, 0, []string{"monster:owl"}, "Nanquim")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{2},
		players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12},
		reveal:  []string{"Goblin"}, theatre: theatre, setup: true,
	})
	if _, err := a.submitFor(t, a.ana, e, "Nanquim", 8); err != nil {
		t.Fatalf("SubmitInitiative(Nanquim) error = %v", err)
	}
	e = a.begin(t, a.get(t, a.master))
	if !theatre {
		a.castStand(t, map[string][2]int32{"Nanquim": {5, 5}, "Pensantus": {10, 9}, "Sálvia": {1, 1}, "Toren": {8, 5}, "Goblin": {7, 5}})
	}
	e = a.passTo(t, e, "Nanquim")
	return a, e
}

// The owl (Strength 3): 3 ft of long jump and no high jump, for its player and the master.
func TestAFamiliarReadsItsJumpLimits(t *testing.T) {
	t.Parallel()
	for name, theatre := range map[string]bool{"on a map": false, "without a map": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _ := familiarFight(t, theatre)
			wantJumps(t, a, a.ana, "Nanquim", 30, 15, 0, 0)
			wantJumps(t, a, a.master, "Nanquim", 30, 15, 0, 0)
		})
	}
}

// What the options say is what SpendMovement holds: the owl's player cannot jump past the standing limit, 1,5 ft.
func TestAFamiliarsJumpIsHeldToItsLimitWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := familiarFight(t, true)
	_, err := a.jumpSpend(t, a.ana, e, "Nanquim", longKind, 20)
	wantBlockedBy(t, "a jump of 2 ft", err, reasonTooFar)
	if _, err := a.jumpSpend(t, a.ana, e, "Nanquim", longKind, 10); err != nil {
		t.Fatalf("a jump of 1 ft error = %v", err)
	}
}

// And MoveCombatant: the owl's player cannot land a long jump one square (5 ft) away.
func TestAFamiliarsJumpIsHeldToItsLimitOnAMap(t *testing.T) {
	t.Parallel()
	a, e := familiarFight(t, false)
	_, err := a.ana.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Nanquim"), IdempotencyKey: newKey(),
		Col: 6, Row: 5, Jump: playv1.JumpKind_JUMP_KIND_LONG,
	}))
	wantBlockedBy(t, "a long jump of 5 ft", err, reasonTooFar)
}
