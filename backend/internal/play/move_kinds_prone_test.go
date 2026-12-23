package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A prone creature (SRD 5.1, "Being Prone"): it can only crawl, 1 extra foot for
// each foot, and it does not jump until it stands. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// reasonStandUpFirst is the refusal of a prone creature asked to jump or to take
// off.
const reasonStandUpFirst = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_STAND_UP_FIRST

// proneTheatre is a combat without a map with Toren (30 ft, on turn) prone.
func proneTheatre(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmed(t)
	e := a.theatreThree(t)
	a.setConditions(t, e, "Toren", "condition:prone")
	return a, e
}

// Red: 10 ft asked costs 20, for the player and for the master.
func TestAProneCreaturePaysTwiceToCrawlWithoutAMap(t *testing.T) {
	t.Parallel()
	for name, asMaster := range map[string]bool{"the player": false, "the master": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := proneTheatre(t)
			u := a.caio
			if asMaster {
				u = a.master
			}
			a.mustSpend(t, u, e, "Toren", 10)
			toren := a.theatreCombatant(t, a.master, "Toren")
			if toren.GetMovementUsedDft() != 200 || toren.GetMovementLeftDft() != 100 {
				t.Errorf("used %d, left %d; want 200 and 100", toren.GetMovementUsedDft(), toren.GetMovementLeftDft())
			}
		})
	}
}

// Red: the line of the log and the undo of a crawl.
func TestTheLogAndTheUndoOfACrawlWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := proneTheatre(t)
	a.mustSpend(t, a.caio, e, "Toren", 10)
	for _, u := range []*user{a.master, a.caio} {
		got := lastMove(t, a.log(t, u, e))
		if got == nil || got.GetDistanceDft() != 100 || got.GetSpentDft() != 200 || !got.GetMoveCrawling() {
			t.Errorf("the log = %v, want distance 100, spent 200, crawling", got)
		}
	}
	a.undoLast(t, e)
	if toren := a.theatreCombatant(t, a.master, "Toren"); toren.GetMovementUsedDft() != 0 || toren.GetMovementLeftDft() != 300 {
		t.Errorf("after the undo used %d, left %d; want 0 and 300", toren.GetMovementUsedDft(), toren.GetMovementLeftDft())
	}
}

// Red: 20 ft of crawl costs 40, past the 30 ft of speed.
func TestACrawlPastTheMovementLeftIsTooFarWithoutAMap(t *testing.T) {
	t.Parallel()
	a, e := proneTheatre(t)
	_, err := a.spend(t, a.caio, e, "Toren", 20)
	wantBlockedBy(t, "a crawl of 20 ft", err, reasonTooFar)
}

// Control: standing, 10 ft costs 10.
func TestAStandingCreaturePaysTheFeetItAsksWithoutAMap(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.theatreThree(t)
	a.mustSpend(t, a.caio, e, "Toren", 10)
	if toren := a.theatreCombatant(t, a.master, "Toren"); toren.GetMovementUsedDft() != 100 {
		t.Errorf("used %d, want 100", toren.GetMovementUsedDft())
	}
}

// proneCave is the cave with Toren prone on (6,7), on turn.
func proneCave(t *testing.T) *cave {
	t.Helper()
	c := newCave(t)
	c.fight(t)
	conditioned("Toren", "condition:prone")(t, c)
	return c
}

// Red: a player's long and high jump are refused while prone, with nothing spent
// and nobody moved.
func TestAProneCreatureDoesNotJump(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*playv1.MoveCombatantRequest){
		"long": jumpTo(playv1.JumpKind_JUMP_KIND_LONG), "high": highJump(20),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := proneCave(t)
			before := c.moveRowOf(t, "Toren")
			_, err := c.move(t, c.caio, "Toren", 7, 7, edit)
			wantBlockedBy(t, "a prone "+name+" jump", err, reasonStandUpFirst)
			if got := c.moveRowOf(t, "Toren"); got != before {
				t.Errorf("a refused jump changed Toren: %v, was %v", got, before)
			}
		})
	}
}

// Red: the preview of the long jump refuses a player the same way.
func TestTheJumpPreviewOfAProneCreatureIsRefused(t *testing.T) {
	t.Parallel()
	c := proneCave(t)
	_, err := c.jumpOptions(t, c.caio, "Toren")
	wantBlockedBy(t, "GetMoveOptions of a prone jump", err, reasonStandUpFirst)
}

// Control: standing up first, the jump works.
func TestStandingUpFirstTheJumpWorks(t *testing.T) {
	t.Parallel()
	c := proneCave(t)
	if _, err := c.standUp(t, c.caio, c.get(t, c.master), "Toren"); err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
	c.mustMove(t, c.caio, "Toren", 7, 7, jumpTo(playv1.JumpKind_JUMP_KIND_LONG))
}

// Control: the master's jump of a prone creature is let through.
func TestTheMasterMayJumpAProneCreature(t *testing.T) {
	t.Parallel()
	c := proneCave(t)
	req := &playv1.MoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, "Toren"), IdempotencyKey: newKey(),
		Col: 7, Row: 7, Jump: playv1.JumpKind_JUMP_KIND_LONG,
	}
	if _, err := c.master.combat.MoveCombatant(t.Context(), connect.NewRequest(req)); err != nil {
		t.Fatalf("the master's jump of a prone creature = %v", err)
	}
}

// Red: a prone creature in the air does not jump either: the condition decides,
// not whether it crawls.
func TestAProneFlierDoesNotJump(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 30, 60)
	conditioned("Toren", "condition:prone")(t, c)
	_, err := c.move(t, c.caio, "Toren", 7, 7, jumpTo(longKind))
	wantBlockedBy(t, "a prone flier's jump", err, reasonStandUpFirst)
	_, err = c.jumpOptions(t, c.caio, "Toren")
	wantBlockedBy(t, "a prone flier's jump preview", err, reasonStandUpFirst)
	wantUsed(t, c, 0)
}

// Control: the master reads the long jump's squares of a prone creature.
func TestTheMasterReadsTheJumpPreviewOfAProneCreature(t *testing.T) {
	t.Parallel()
	c := proneCave(t)
	if _, err := c.jumpOptions(t, c.master, "Toren"); err != nil {
		t.Fatalf("the master's GetMoveOptions(jump) = %v", err)
	}
}

// standUpFirst reads JumpLimits.stand_up_first of Toren's options, as u.
func standUpFirst(t *testing.T, a *armed, u *user) bool {
	t.Helper()
	j := a.mustOptions(t, u, a.get(t, u), "Toren").GetOptions().GetJumps()
	if j == nil {
		t.Fatal("the options have no jumps")
	}
	return j.GetStandUpFirst()
}

// Red: stand_up_first is true for the player of a prone creature, on the ground
// or in the air, and false for the master's call.
func TestTheJumpLimitsSayAPlayerMustStandUpFirst(t *testing.T) {
	t.Parallel()
	for name, fly := range map[string]int{"on the ground": 0, "in the air": 60} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := modeCave(t, 30, fly)
			if standUpFirst(t, c.armed, c.caio) {
				t.Error("standing: stand_up_first = true")
			}
			conditioned("Toren", "condition:prone")(t, c)
			if !standUpFirst(t, c.armed, c.caio) {
				t.Error("the player: stand_up_first = false, want true")
			}
			if standUpFirst(t, c.armed, c.master) {
				t.Error("the master: stand_up_first = true, want false")
			}
		})
	}
}

// Red: without a map the options still have the jumps, with no running start
// after a spend, and say a prone player must stand up first.
func TestTheJumpLimitsWithoutAMap(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.theatreThree(t)
	a.mustSpend(t, a.caio, e, "Toren", 10)
	if standUpFirst(t, a, a.caio) {
		t.Error("standing: stand_up_first = true")
	}
	if a.mustOptions(t, a.caio, a.get(t, a.caio), "Toren").GetOptions().GetJumps().GetRunningStart() {
		t.Error("running_start = true, want false: nothing measures the walk")
	}
	a.setConditions(t, e, "Toren", "condition:prone")
	if !standUpFirst(t, a, a.caio) {
		t.Error("the player: stand_up_first = false, want true")
	}
	if standUpFirst(t, a, a.master) {
		t.Error("the master: stand_up_first = true, want false")
	}
}

// Standing up is paid from the most left by any way the creature may choose, the number its counter shows: a flier on
// the ground with nothing left on foot and 20 ft left in the air stands up, and with 10 ft left it does not.
func TestAGroundedFlierStandsUpOnTheMostItHasLeft(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		used  int32
		stood bool
	}{"20 ft left in the air": {300, true}, "10 ft left in the air": {400, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := modeCave(t, 30, 50)
			c.setAirborne(t, "Toren", false)
			conditioned("Toren", "condition:prone")(t, c)
			c.execSQL(t, `UPDATE combatants SET movement_used_dft = $2, movement_used_ft = $3 WHERE id = $1`, c.id(t, "Toren"), tc.used, tc.used/10)
			_, err := c.standUp(t, c.caio, c.get(t, c.master), "Toren")
			if !tc.stood {
				wantBlockedBy(t, "standing up with less than it costs", err, reasonTooFar)
				wantUsed(t, c, tc.used)
				return
			}
			if err != nil {
				t.Fatalf("StandUp() error = %v", err)
			}
			wantUsed(t, c, tc.used+150)
		})
	}
}
