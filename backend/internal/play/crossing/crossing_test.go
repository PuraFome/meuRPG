package crossing

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

func TestChangedAreTheValuesOfOneSideAlone(t *testing.T) {
	in := func(area, c int) bool { return c > area }
	pairs := Pairs([]int{1, 2}, []int{2, 3}, in)
	got := Changed(pairs, Pairs([]int{2}, []int{3}, in), func(p Pair[int, int]) [2]int { return [2]int{p.Area, p.In} })
	want := []Pair[int, int]{{1, 2}, {1, 3}}
	if !slices.Equal(got, want) {
		t.Errorf("Changed() = %v, want %v", got, want)
	}
}

func TestFelt(t *testing.T) {
	for name, tc := range map[string]struct {
		d              zonedef.Def
		listed, spared bool
		want           bool
	}{
		"silence":                     {d: zonedef.Def{Silences: true}, want: true},
		"difficult ground on a map":   {d: zonedef.Def{Difficult: true}, want: true},
		"difficult ground, listed":    {d: zonedef.Def{Difficult: true}, listed: true},
		"slows, listed":               {d: zonedef.Def{Slows: true}, listed: true, want: true},
		"slows, listed, a spared one": {d: zonedef.Def{Slows: true}, listed: true, spared: true},
		"an area that does nothing":   {},
	} {
		if got := Felt(tc.d, tc.listed, tc.spared); got != tc.want {
			t.Errorf("%s: Felt() = %v, want %v", name, got, tc.want)
		}
	}
}
