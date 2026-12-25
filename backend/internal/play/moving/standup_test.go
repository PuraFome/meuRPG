package moving

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestStandingUpCostsNothingToACreatureThatCannot(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		body Body
		want int
	}{
		"prone":                   {body: Body{WalkFt: 30, Prone: true}, want: 150},
		"standing":                {body: Body{WalkFt: 30}},
		"an effect keeps it down": {body: Body{WalkFt: 30, Prone: true, KeptProne: true}},
		"no speed":                {body: Body{WalkFt: 30, Prone: true, Stopped: true}},
		"a very small speed":      {body: Body{WalkFt: 5, Prone: true}, want: 25},
	} {
		if got := tc.body.StandUpCostDFt(grid.SurfaceFloor); got != tc.want {
			t.Errorf("%s: StandUpCostDFt = %d, want %d", name, got, tc.want)
		}
	}
}
