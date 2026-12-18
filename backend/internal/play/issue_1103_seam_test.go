package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// seamTooFarDistant reads TargetInReach.too_far_distant: whether the target is beyond the spell's range doubled by
// Distant Spell (rules.DistantRangeFt). The field does not exist on main; the fix fills the body with the read and
// nothing more, and the body starts with t.Helper().
func seamTooFarDistant(t *testing.T, target *playv1.TargetInReach) bool {
	t.Helper()
	t.Fatalf("seam: the target has no too_far_distant yet; the fix must read TargetInReach.too_far_distant here")
	return false
}
