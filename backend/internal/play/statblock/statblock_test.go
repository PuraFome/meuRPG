package statblock

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The range a basic sheet writes: 0 for a melee attack at the normal reach, the reach of a longer one, the
// range of a thrown or ranged one.
func TestSheetRangeOfFollowsTheBasicSheet(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		at   rules.ActionAttack
		want int
	}{
		{rules.ActionAttack{Melee: true, ReachFt: 5}, 0},
		{rules.ActionAttack{Melee: true, ReachFt: 10}, 10},
		{rules.ActionAttack{Melee: true, ReachFt: 5, RangeFt: 20, LongRangeFt: 60}, 20},
		{rules.ActionAttack{RangeFt: 80, LongRangeFt: 320}, 80},
		{rules.ActionAttack{RangeFt: 900}, 600},
	} {
		if got := sheetRangeOf(&tc.at); got != tc.want {
			t.Errorf("%+v: range %d, want %d", tc.at, got, tc.want)
		}
	}
}
