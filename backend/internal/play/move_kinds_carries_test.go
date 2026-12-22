package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Only a plain walk and a long jump carry the grappled creature: a high jump moves
// nobody, and the master's forced move and placement move only their own creature.
func TestOnlyAWalkAndALongJumpCarryTheGrappledCreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		req  moveRequest
		want bool
	}{
		"a walk":        {moveRequest{}, true},
		"a long jump":   {moveRequest{jump: playv1.JumpKind_JUMP_KIND_LONG}, true},
		"a high jump":   {moveRequest{jump: playv1.JumpKind_JUMP_KIND_HIGH}, false},
		"a forced move": {moveRequest{forced: true}, false},
		"a forced jump": {moveRequest{forced: true, jump: playv1.JumpKind_JUMP_KIND_LONG}, false},
		"a placement":   {moveRequest{place: true}, false},
	} {
		if got := tc.req.carries(); got != tc.want {
			t.Errorf("%s: carries = %v, want %v", name, got, tc.want)
		}
	}
}

// The master's forced move of a grappler is never refused for the drag, with no square to leave the creature on. This one
// needs the database (MEURPG_TEST_DATABASE_URL).
func TestAForcedMoveIsNeverRefusedForTheDrag(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	c := a.arena(t, arenaPlan{})
	c.grappleWon(t)
	c.advance(t, c.hob)
	c.advance(t, "Toren")
	if _, err := c.moveTo(t, a.master, "Pensantus", 3, 2); err != nil {
		t.Fatalf("placing Pensantus: %v", err)
	}
	if _, err := c.frozenMove(t, a.master, "Toren", 3, 1, asForced); err != nil {
		t.Fatalf("the forced move = %v", err)
	}
	if got := c.square(t, c.hob); got != [2]int32{4, 3} {
		t.Errorf("the creature stands on %v after a forced move, want where it was, (4, 3)", got)
	}
}
