package reach

import (
	"slices"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestMarkHolds(t *testing.T) {
	t.Parallel()
	ranged := link.Spell{RangeKind: rules.RangeRanged, RangeFt: 60}
	cases := []struct {
		name     string
		sp       link.Spell
		marked   bool
		isCaster bool
		want     bool
	}{
		{"ranged and marked", ranged, true, false, true},
		{"unmarked", ranged, false, false, false},
		{"the caster", ranged, true, true, false},
		{"touch", link.Spell{RangeKind: rules.RangeTouch}, true, false, true},
		{"a spell attack", link.Spell{RangeKind: rules.RangeRanged, RangeFt: 120, AttackType: "ranged"}, true, false, false},
		{"sight", link.Spell{RangeKind: rules.RangeSight}, true, false, false},
		{"unlimited", link.Spell{RangeKind: rules.RangeUnlimited}, true, false, false},
		{"self", link.Spell{RangeKind: rules.RangeSelf}, true, false, false},
		{"an area spell", link.Spell{RangeKind: rules.RangeRanged, RangeFt: 150, Area: true, AreaTarget: true}, true, false, false},
		{"creatures of your choice", link.Spell{RangeKind: rules.RangeRanged, RangeFt: 60, Area: true}, true, false, true},
		{"self with a reach", link.Spell{RangeKind: rules.RangeSelf, ReachFt: 5}, true, false, true},
	}
	for _, c := range cases {
		if got := MarkHolds(c.sp, 0, c.marked, c.isCaster); got != c.want {
			t.Errorf("%s: MarkHolds = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMarksOf(t *testing.T) {
	t.Parallel()
	canon := func(s string) (string, bool) { return strings.ToLower(s), s != "" }
	m, ok := MarksOf([]string{"a", "b"}, []string{"B"}, canon)
	if !ok || m.At(0) || !m.At(1) || m.At(2) {
		t.Errorf("MarksOf = %v, %v, want b marked", m, ok)
	}
	if _, ok := MarksOf([]string{"a"}, []string{"C"}, canon); ok {
		t.Errorf("a mark outside the targets was accepted")
	}
}

func TestReadTargets(t *testing.T) {
	t.Parallel()
	canon := func(s string) (string, bool) { return strings.ToLower(s), s != "" && s != "ghost" }
	cases := []struct {
		name      string
		raw, mark []string
		most      int
		want      string
		marked    int // the index marked, -1 for none
	}{
		{"a good list", []string{"A", "b"}, []string{"B"}, 2, "", 1},
		{"no mark", []string{"a"}, nil, 2, "", -1},
		{"too many", []string{"a", "b", "c"}, nil, 2, "target_ids must have at most 2 entries", -1},
		{"a repeat", []string{"a", "b", "a"}, nil, 3, "target_ids[2] repeats a character", -1},
		{"not a character", []string{"a", "ghost"}, nil, 3, NotFound, -1},
		{"a mark outside the targets", []string{"a"}, []string{"b"}, 2, "beyond_reach_ids must be among the target_ids", -1},
	}
	for _, c := range cases {
		ids, m, got := ReadTargets(c.raw, c.mark, c.most, canon)
		if got != c.want {
			t.Errorf("%s: reason = %q, want %q", c.name, got, c.want)
			continue
		}
		if want := lowered(c.raw); got == "" && !slices.Equal(ids, want) {
			t.Errorf("%s: ids = %v, want %v", c.name, ids, want)
		}
		for i := range c.raw {
			if got == "" && m.At(i) != (i == c.marked) {
				t.Errorf("%s: At(%d) = %v", c.name, i, m.At(i))
			}
		}
	}
}

// lowered is the ids as the test's canon writes them.
func lowered(raw []string) []string {
	var out []string
	for _, r := range raw {
		out = append(out, strings.ToLower(r))
	}
	return out
}
