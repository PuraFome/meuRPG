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
