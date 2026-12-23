package measure

import (
	"math"
	"testing"
)

func TestCount(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   int
		want int32
	}{{-1, 0}, {0, 0}, {40, 40}, {math.MaxInt32, math.MaxInt32}, {math.MaxInt, math.MaxInt32}} {
		if got := Count(c.in); got != c.want {
			t.Errorf("Count(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
