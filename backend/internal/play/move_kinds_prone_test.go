package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A prone creature (SRD 5.1, "Being Prone"): it can only crawl, 1 extra foot for
// each foot, and it does not jump until it stands. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// reasonStandUpFirst is the refusal STAND_UP_FIRST, a prone creature asked to
// jump. The generated enum does not have the name yet, so the number stands here.
const reasonStandUpFirst = playv1.EncounterBlockedReason(153)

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
