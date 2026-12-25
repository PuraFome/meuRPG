package crossing

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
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

func TestDifferingAreTheCreaturesReadOtherwise(t *testing.T) {
	word := func(state playv1.CombatantState, hidden bool) func(string) Reading {
		return func(id string) Reading { return ReadingOf(&playv1.Combatant{Id: id, State: state}, hidden) }
	}
	self := func(id string) string { return id }
	hurt, down := playv1.CombatantState_COMBATANT_STATE_HURT, playv1.CombatantState_COMBATANT_STATE_DOWN
	for name, tc := range map[string]struct {
		was, is     []string
		wasAs, isAs func(string) Reading
		want        []string
	}{
		"read the same":             {was: []string{"a"}, is: []string{"a"}, wasAs: word(hurt, false), isAs: word(hurt, false)},
		"another word, both sides":  {was: []string{"a"}, is: []string{"a"}, wasAs: word(hurt, false), isAs: word(down, false), want: []string{"a", "a"}},
		"a hidden one that changed": {was: []string{"a"}, is: []string{"a"}, wasAs: word(hurt, true), isAs: word(down, true)},
		"the one skipped":           {was: []string{"skipped"}, wasAs: word(hurt, false)},
		"one that left and came":    {was: []string{"a"}, is: []string{"b"}, wasAs: word(hurt, false), isAs: word(hurt, false), want: []string{"a", "b"}},
	} {
		if got := Differing(tc.was, tc.is, self, "skipped", tc.wasAs, tc.isAs); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Differing() = %v, want %v", name, got, tc.want)
		}
	}
}
