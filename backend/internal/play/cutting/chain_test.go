package cutting

import (
	"slices"
	"testing"
)

func TestChainGivesEachBardItsOwnTotals(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		damage      bool
		rolled, end int32
		dice        []int32
		want        []Step
	}{
		"one die off a check":                     {false, 0, 7, []int32{5}, []Step{{12, 7}}},
		"two dice off an attack":                  {false, 0, 4, []int32{5, 3}, []Step{{12, 7}, {7, 4}}},
		"a check below zero":                      {false, 0, -2, []int32{3}, []Step{{1, -2}}},
		"a damage with one die":                   {true, 8, 3, []int32{2}, []Step{{8, 3}}},
		"a halved damage with two dice":           {true, 8, 2, []int32{2, 1}, []Step{{8, 6}, {6, 2}}},
		"a doubled damage with two dice":          {true, 6, 6, []int32{2, 1}, []Step{{6, 4}, {4, 6}}},
		"a damage never below zero":               {true, 3, 0, []int32{5, 2}, []Step{{3, 0}, {0, 0}}},
		"a damage rolled below zero reads zeroes": {true, -1, 0, []int32{2}, []Step{{0, 0}}},
		"no die": {true, 8, 8, nil, []Step{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := Chain(tc.damage, tc.rolled, tc.end, tc.dice); !slices.Equal(got, tc.want) {
				t.Errorf("Chain(%v, %d, %d, %v) = %v, want %v", tc.damage, tc.rolled, tc.end, tc.dice, got, tc.want)
			}
		})
	}
}
