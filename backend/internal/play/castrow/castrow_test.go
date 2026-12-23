package castrow

import (
	"slices"
	"testing"
)

func TestAudience(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		kept     []string
		everyone bool
		inScene  []string
		want     []string // nil is none kept
	}{
		{"a cast being made", []string{}, false, []string{"b", "a"}, []string{"a", "b"}},
		{"made with nobody in the scene", []string{}, false, nil, []string{}},
		{"made with the scene open to all", []string{}, true, nil, nil},
		{"finished with other players", []string{"b"}, false, []string{"a", "b"}, []string{"a", "b"}},
		{"finished with the scene open to all", []string{"a"}, true, nil, nil},
		{"none kept stays none", nil, false, []string{"a"}, nil},
	} {
		got := Audience(tc.kept, tc.everyone, tc.inScene)
		if (got == nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Audience() = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}

func TestOutside(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name            string
		kept            []string
		outsideNow, out bool
	}{
		{"in the list", []string{"a"}, true, false},
		{"not in the list", []string{"b"}, false, true},
		{"an empty list is nobody", []string{}, false, true},
		{"none kept, out now", nil, true, true},
		{"none kept, in now", nil, false, false},
	} {
		if got := Outside(tc.kept, "a", tc.outsideNow); got != tc.out {
			t.Errorf("%s: Outside() = %t, want %t", tc.name, got, tc.out)
		}
	}
}

func TestReaders(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		kept     []string
		sceneAll bool
		inScene  []string
		caster   string
		all      bool
		want     []string
	}{
		{name: "none kept, scene open to all", sceneAll: true, caster: "a", all: true},
		{name: "none kept, the scene now", inScene: []string{"b"}, caster: "a", want: []string{"a", "b"}},
		{name: "the kept audience, not the scene", kept: []string{"c"}, sceneAll: true, want: []string{"c"}},
		{name: "an empty audience and an NPC caster", kept: []string{}, sceneAll: true},
	} {
		all, got := Readers(tc.kept, tc.sceneAll, tc.inScene, tc.caster)
		if all != tc.all || !slices.Equal(got, tc.want) {
			t.Errorf("%s: Readers() = %t %v, want %t %v", tc.name, all, got, tc.all, tc.want)
		}
	}
}

func TestChanged(t *testing.T) {
	t.Parallel()
	type row struct{ id, left int }
	got := Changed([]row{{1, 9}, {2, 9}, {3, 9}}, []row{{1, 9}, {2, 3}, {4, 9}})
	want := []row{{2, 9}, {3, 9}, {2, 3}, {4, 9}}
	if !slices.Equal(got, want) {
		t.Errorf("Changed() = %v, want %v", got, want)
	}
}
