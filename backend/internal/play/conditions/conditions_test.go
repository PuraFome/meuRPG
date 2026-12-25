package conditions

import (
	"slices"
	"testing"
)

func TestWithAndWithout(t *testing.T) {
	t.Parallel()
	all, added := With([]string{"a"}, []string{"a", "b"})
	if !slices.Equal(all, []string{"a", "b"}) || !slices.Equal(added, []string{"b"}) {
		t.Errorf("With = %v, added %v", all, added)
	}
	if got := Without(all, added); !slices.Equal(got, []string{"a"}) {
		t.Errorf("Without = %v", got)
	}
}

// The life of a condition with two sources, over the three lists a combatant keeps.
func TestTwoSources(t *testing.T) {
	t.Parallel()
	const b, p, x = "condition:blinded", "condition:prone", "condition:exhaustion"
	for _, tc := range []struct {
		name string
		got  []string
		want []string
	}{
		{"a condition no effect gives stands", Standing([]string{b, p}, []string{p}, nil), []string{b}},
		{"one an effect gives stands when own lists it", Standing([]string{b, p}, []string{p}, []string{p}), []string{b, p}},
		{"a second source goes into own", Own([]string{b}, []string{b}, nil, []string{b}, nil), []string{b}},
		{"a source of what no effect gives does not", Own([]string{b}, nil, nil, []string{b}, nil), []string{}},
		{"exhaustion is never there", Own([]string{x}, []string{x}, nil, []string{x}, nil), []string{}},
		{"a write without a source keeps own", Own([]string{b}, []string{b}, []string{b}, nil, nil), []string{b}},
		{"taking the source off empties own", Own([]string{b}, []string{b}, []string{b}, nil, []string{b}), []string{}},
		{"a condition taken off the list leaves own", Own(nil, []string{b}, []string{b}, nil, nil), []string{}},
		{"a source that ends leaves an effect's condition", Drop([]string{b, p}, []string{b}, []string{b, p}), []string{b}},
		// After a refresh, own is what stood before among what the effects give now.
		{"an effect on a condition already there", Own([]string{b}, []string{b}, nil, Standing([]string{b}, nil, nil), nil), []string{b}},
		{"an effect that gives what only it gave", Own([]string{b}, []string{b}, nil, Standing([]string{b}, []string{b}, nil), nil), []string{}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

func TestListed(t *testing.T) {
	t.Parallel()
	given := []string{"condition:unconscious", "condition:blinded", "condition:prone", "condition:exhaustion"}
	want := []string{"condition:blinded", "condition:exhaustion", "condition:prone", "condition:unconscious"}
	if got := Listed(given); !slices.Equal(got, want) {
		t.Errorf("Listed = %v, want %v", got, want)
	}
	if given[0] != "condition:unconscious" {
		t.Errorf("Listed changed the list it was given: %v", given)
	}
}
