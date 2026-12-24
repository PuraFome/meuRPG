package zonedef

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

func TestMembersReadAndWrite(t *testing.T) {
	t.Parallel()
	if got := ReadMembers(nil); got != nil {
		t.Errorf("ReadMembers(NULL) = %v, want nil: a zone on a map", got)
	}
	for name, raw := range map[string]string{"empty": `[]`, "two groups": `[{"id":"a"},{"id":"b","near":true}]`} {
		m := ReadMembers([]byte(raw))
		if m == nil || string(m.JSON()) != raw {
			t.Errorf("%s: read and written = %v", name, m)
		}
	}
	if got := string(Members(nil).JSON()); got != `[]` {
		t.Errorf("JSON of no list = %s, want []", got)
	}
}

func TestMembersInsideNearAndSame(t *testing.T) {
	t.Parallel()
	m := Listed([]string{"a", "b", "a"}).With("b", true)
	if len(m) != 2 || !m.Inside("a") || m.Near("a") || m.Inside("b") || !m.Near("b") || !m.Has("b") || m.Has("c") {
		t.Errorf("list = %v, want a inside and b near", m)
	}
	if !m.Same(Members{{ID: "b", Near: true}, {ID: "a"}}) || m.Same(Listed([]string{"a", "b"})) || m.Same(m.Without("a")) {
		t.Errorf("Same of %v: the order does not count, the group and the creatures do", m)
	}
}

func TestMembersDiff(t *testing.T) {
	t.Parallel()
	before := Members{{ID: "stays"}, {ID: "closer", Near: true}, {ID: "away"}, {ID: "gone"}}
	after := Members{{ID: "stays"}, {ID: "closer"}, {ID: "away", Near: true}, {ID: "new"}}
	entered, nowNear, left := Diff(before, after)
	if !slices.Equal(entered, []string{"closer", "new"}) || !slices.Equal(nowNear, []string{"away"}) || !slices.Equal(left, []string{"gone"}) {
		t.Errorf("Diff = %v, %v, %v", entered, nowNear, left)
	}
}

func TestLaidForWithoutAMapTakesAnyNumberOfTargets(t *testing.T) {
	t.Parallel()
	guardians := link.Spell{Key: "spell:spirit-guardians"}
	if got := LaidFor(guardians, 3, true); !got.ZoneLaid || !got.Area {
		t.Errorf("without a map = %+v, want the zone's, an area", got)
	}
	if got := LaidFor(guardians, 3, false); !got.ZoneLaid || got.Area {
		t.Errorf("on a map = %+v, want the zone's, its own area mark", got)
	}
	if got := LaidFor(link.Spell{Key: "spell:bless"}, 1, true); got.ZoneLaid || got.Area {
		t.Errorf("a spell with no zone = %+v, want it unchanged", got)
	}
}
