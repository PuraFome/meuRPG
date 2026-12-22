package heldmsg

import (
	"slices"
	"testing"
)

func TestUntoldTellsEachOneOncePerChange(t *testing.T) {
	t.Parallel()
	var told []string
	steps := []struct{ users, want []string }{
		{[]string{"u1"}, []string{"", "u1"}},
		{[]string{"u1"}, nil},
		{[]string{"u2", "u1"}, []string{"u2"}},
	}
	for i, s := range steps {
		if got := Untold(&told, s.users); !slices.Equal(got, s.want) {
			t.Errorf("step %d: Untold(%v) = %q, want %q", i, s.users, got, s.want)
		}
	}
}
