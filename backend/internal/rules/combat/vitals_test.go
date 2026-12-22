package combat

import "testing"

// TestApplyTempHP: temporary hit points do not stack, the creature keeps the larger
// (SRD 5.1, "Temporary Hit Points").
func TestApplyTempHP(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                 string
		current, amount      int
		wantTemp, wantGained int
	}{
		{"none yet", 0, 5, 5, 5},
		{"a larger amount replaces", 3, 5, 5, 2},
		{"a smaller amount changes nothing", 8, 5, 8, 0},
		{"an equal amount changes nothing", 5, 5, 5, 0},
		{"a negative amount counts as 0", 4, -2, 4, 0},
		{"nothing given", 0, 0, 0, 0},
	} {
		got := ApplyTempHP(tc.current, tc.amount)
		if got.TempHP != tc.wantTemp || got.Gained != tc.wantGained {
			t.Errorf("%s: ApplyTempHP(%d, %d) = %+v, want %d and %d gained", tc.name, tc.current, tc.amount, got, tc.wantTemp, tc.wantGained)
		}
	}
}

// At 0 hit points the temporary hit points still take the damage first: what is left over is the Excess.
func TestApplyDamageAtZeroLeavesWhatGetsThroughAsExcess(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ temp, amount, absorbed, left, excess int }{
		{5, 3, 3, 2, 0}, {5, 5, 5, 0, 0}, {5, 8, 5, 0, 3}, {0, 4, 0, 0, 4}, {5, 0, 0, 5, 0},
	} {
		r := ApplyDamage(0, c.temp, c.amount)
		if r.Absorbed != c.absorbed || r.TempHP != c.left || r.Excess != c.excess || r.HP != 0 || r.FellToZero {
			t.Errorf("ApplyDamage(0, %d, %d) = %+v", c.temp, c.amount, r)
		}
	}
}
