package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// seamTooFarDistant reads TargetInReach.too_far_distant: whether the target is beyond the spell's range doubled by
// Distant Spell (rules.DistantRangeFt). The body is the read and nothing more, after t.Helper().
func seamTooFarDistant(t *testing.T, target *playv1.TargetInReach) bool {
	t.Helper()
	return target.GetTooFarDistant()
}
