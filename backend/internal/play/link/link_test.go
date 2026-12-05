package link

import (
	"errors"
	"reflect"
	"testing"
)

// expect fails the test when got differs from want (deep comparison).
func expect(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func TestOutsideSpellGrantedRitual(t *testing.T) {
	tests := []struct {
		name   string
		grants []OutsideGrant
		want   bool
	}{
		{"a spell with no grant is not granted as a ritual", nil, false},
		{"a grant that needs no ritual does not grant the ritual", []OutsideGrant{{}}, false},
		{"a ritual-only grant lets the spell be cast as a ritual", []OutsideGrant{{RitualOnly: true}}, true},
		{"one ritual-only grant among others is enough", []OutsideGrant{{}, {RitualOnly: true}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, OutsideSpell{Grants: tt.grants}.GrantedRitual(), tt.want)
		})
	}
}

func TestOutsideSpellGrantedWithoutSlot(t *testing.T) {
	tests := []struct {
		name   string
		grants []OutsideGrant
		want   bool
	}{
		{"a spell with no grant is not cast without a slot", nil, false},
		{"a ritual-only grant does not cast the spell without a slot", []OutsideGrant{{RitualOnly: true}}, false},
		{"a grant that is not ritual-only casts the spell without a slot", []OutsideGrant{{}}, true},
		{"one plain grant among ritual-only ones is enough", []OutsideGrant{{RitualOnly: true}, {}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, OutsideSpell{Grants: tt.grants}.GrantedWithoutSlot(), tt.want)
		})
	}
}

func TestOutsideSpellHasFreeSlot(t *testing.T) {
	slots := []CastSlot{{Level: 1, Free: 2}, {Level: 3, Pact: true, Free: 1}}
	tests := []struct {
		name  string
		slots []CastSlot
		level int
		pact  bool
		want  bool
	}{
		{"no slots means no free slot", nil, 1, false, false},
		{"a slot of the same level and kind is found", slots, 1, false, true},
		{"a pact slot is found when a pact slot is asked", slots, 3, true, true},
		{"the level must match", slots, 2, false, false},
		{"the pact kind must match: a pact slot is not a normal slot", slots, 3, false, false},
		{"the pact kind must match: a normal slot is not a pact slot", slots, 1, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, OutsideSpell{Slots: tt.slots}.HasFreeSlot(tt.level, tt.pact), tt.want)
		})
	}
}

func TestOutsideSpellGrantIndex(t *testing.T) {
	grants := []OutsideGrant{
		{Source: "a"},
		{Source: "b", RitualOnly: true},
		{Source: "c"},
		{Source: "b"},
	}
	tests := []struct {
		name   string
		grants []OutsideGrant
		source string
		ritual bool
		want   int
	}{
		{"no grant gives -1", nil, "", false, -1},
		{"with no source the first non-ritual grant wins", grants, "", false, 0},
		{"with no source the first ritual grant is the ritual one", grants, "", true, 1},
		{"a given source picks the grant of that source and way", grants, "b", false, 3},
		{"a given source picks its ritual grant when casting as a ritual", grants, "b", true, 1},
		{"a source with no grant of the asked way gives -1", grants, "a", true, -1},
		{"an unknown source gives -1", grants, "z", false, -1},
		{"no ritual grant at all gives -1 for a ritual", []OutsideGrant{{Source: "a"}}, "", true, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, OutsideSpell{Grants: tt.grants}.GrantIndex(tt.source, tt.ritual), tt.want)
		})
	}
}

func TestOutsideGrantLevelOr(t *testing.T) {
	tests := []struct {
		name  string
		grant *OutsideGrant
		own   int
		want  int
	}{
		{"no grant keeps the spell's own level", nil, 2, 2},
		{"a grant that sets no level keeps the spell's own level", &OutsideGrant{}, 2, 2},
		{"a grant that casts higher than the spell's level wins", &OutsideGrant{CastLevel: 5}, 2, 5},
		{"a grant that casts lower than the spell's level does not lower it", &OutsideGrant{CastLevel: 1}, 2, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.grant.LevelOr(tt.own), tt.want)
		})
	}
}

func TestOutsideGrantSourceOf(t *testing.T) {
	tests := []struct {
		name  string
		grant *OutsideGrant
		want  string
	}{
		{"no grant has no source", nil, ""},
		{"a grant gives its source", &OutsideGrant{Source: "feat:magic-initiate"}, "feat:magic-initiate"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.grant.SourceOf(), tt.want)
		})
	}
}

func TestSpellScorchingRays(t *testing.T) {
	sp := Spell{Level: 2}
	tests := []struct {
		name      string
		slotLevel int
		want      int
	}{
		{"three rays at the spell's own level", 2, 3},
		{"one more ray for the first level above", 3, 4},
		{"one more ray for each level above", 5, 6},
		{"a slot below the spell's level stays at three rays", 1, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, sp.ScorchingRays(tt.slotLevel), tt.want)
		})
	}
}

func TestGrantCastLevel(t *testing.T) {
	tests := []struct {
		name       string
		noSlot     bool
		level, own int
		want       int
	}{
		{"a cast with a slot keeps no grant level", false, 3, 2, 0},
		{"a cast with no slot at the spell's own level keeps none", true, 2, 2, 0},
		{"a cast with no slot above the spell's own level keeps its level", true, 4, 2, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, GrantCastLevel(tt.noSlot, tt.level, tt.own), tt.want)
		})
	}
}

func TestSpellHoldsToRange(t *testing.T) {
	tests := []struct {
		name  string
		first bool
		i     int
		want  bool
	}{
		{"a spell whose targets do not hang off the first holds every target to range", false, 2, true},
		{"a spell whose others hang off the first holds the first to range", true, 0, true},
		{"a spell whose others hang off the first does not hold the others", true, 1, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, Spell{WithinFirst: tt.first}.HoldsToRange(tt.i), tt.want)
		})
	}
}

func TestSpellListedSlackFt(t *testing.T) {
	tests := []struct {
		name string
		sp   Spell
		want int
	}{
		{"a spell hanging off the first has the slack of WithinFt", Spell{WithinFirst: true, WithinFt: 30, RangeExtraFt: 10}, 30},
		{"another spell has the slack of its range extra", Spell{WithinFt: 30, RangeExtraFt: 10}, 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.sp.ListedSlackFt(), tt.want)
		})
	}
}

func TestSpellClosePairs(t *testing.T) {
	tests := []struct {
		name string
		sp   Spell
		n    int
		want [][2]int
	}{
		{"a spell with no WithinFt limits no pair", Spell{WithinFirst: true}, 3, nil},
		{"a spell with no WithinFt and targets apart limits no pair", Spell{}, 3, nil},
		{"with WithinFirst false every pair is limited", Spell{WithinFt: 30}, 3, [][2]int{{0, 1}, {0, 2}, {1, 2}}},
		{"with WithinFirst true only the first with each other one", Spell{WithinFt: 30, WithinFirst: true}, 3, [][2]int{{0, 1}, {0, 2}}},
		{"one target makes no pair", Spell{WithinFt: 30}, 1, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.sp.ClosePairs(tt.n), tt.want)
		})
	}
}

func TestImageAudienceUnion(t *testing.T) {
	tests := []struct {
		name string
		a, b ImageAudience
		want ImageAudience
	}{
		{"everyone on the left is everyone", ImageAudience{Everyone: true}, ImageAudience{UserIDs: []string{"u1"}}, ImageAudience{Everyone: true}},
		{"everyone on the right is everyone", ImageAudience{UserIDs: []string{"u1"}}, ImageAudience{Everyone: true}, ImageAudience{Everyone: true}},
		{
			"two player lists join without repeats, a first then the new ones of b",
			ImageAudience{UserIDs: []string{"u1", "u2"}},
			ImageAudience{UserIDs: []string{"u2", "u3"}},
			ImageAudience{UserIDs: []string{"u1", "u2", "u3"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.a.Union(tt.b), tt.want)
		})
	}
}

func TestImageAudienceUnionLeavesAAlone(t *testing.T) {
	ids := make([]string, 1, 4)
	ids[0] = "u1"
	a := ImageAudience{UserIDs: ids}
	a.Union(ImageAudience{UserIDs: []string{"u2"}})
	expect(t, a.UserIDs, []string{"u1"})
	expect(t, ids[:2], []string{"u1", ""})
}

func TestTraitsHasFlag(t *testing.T) {
	tr := Traits{Flags: []string{"never-surprised", "other"}}
	tests := []struct {
		name string
		flag string
		want bool
	}{
		{"a flag the traits carry is found", "never-surprised", true},
		{"a flag the traits do not carry is not found", "missing", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tr.HasFlag(tt.flag), tt.want)
		})
	}
}

func TestGridOK(t *testing.T) {
	tests := []struct {
		name string
		grid Grid
		want bool
	}{
		{"columns and rows above zero make a grid", Grid{Columns: 10, Rows: 8}, true},
		{"zero columns is no grid", Grid{Rows: 8}, false},
		{"zero rows is no grid", Grid{Columns: 10}, false},
		{"the zero grid is no grid", Grid{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expect(t, tt.grid.OK(), tt.want)
		})
	}
}

func TestPointsError(t *testing.T) {
	err := &PointsError{Err: ErrNotEnoughPoints, Needed: 3, Available: 1}
	t.Run("the message is the wrapped refusal's", func(t *testing.T) {
		expect(t, err.Error(), ErrNotEnoughPoints.Error())
	})
	t.Run("errors.Is finds the refusal it wraps", func(t *testing.T) {
		expect(t, errors.Is(err, ErrNotEnoughPoints), true)
	})
	t.Run("errors.Is does not find another refusal", func(t *testing.T) {
		expect(t, errors.Is(err, ErrNoFreeSlot), false)
	})
}
