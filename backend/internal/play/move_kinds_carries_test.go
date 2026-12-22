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
