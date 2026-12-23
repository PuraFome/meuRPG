package apiwords

import (
	"slices"
	"strings"
	"testing"
)

func TestSummonNames(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 40)
	for name, c := range map[string]struct {
		raw  []string
		n    int
		want []string // nil: refused
	}{
		"none":             {nil, 2, []string{"", ""}},
		"one for each":     {[]string{"Rex", ""}, 2, []string{"Rex", ""}},
		"the longest":      {[]string{long}, 1, []string{long}},
		"too long":         {[]string{long + "a"}, 1, nil},
		"two lines":        {[]string{"a\nb"}, 1, nil},
		"fewer than asked": {[]string{"Rex"}, 2, nil},
		"more than asked":  {[]string{"a", "b"}, 1, nil},
	} {
		got, err := SummonNames(c.raw, c.n)
		if (err != nil) != (c.want == nil) || !slices.Equal(got, c.want) {
			t.Errorf("%s: SummonNames(%q, %d) = %q, %v; want %q", name, c.raw, c.n, got, err, c.want)
		}
	}
}
