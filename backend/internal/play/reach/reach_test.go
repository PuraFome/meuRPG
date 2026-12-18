package reach

import "testing"

func TestBeyondIsPastTheRangeAndItsSlack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dist, limit, slack int32
		want               bool
	}{{60, 60, 0, false}, {61, 60, 0, true}, {65, 60, 5, false}, {66, 60, 5, true}} {
		if got := Beyond(c.dist, c.limit, c.slack); got != c.want {
			t.Errorf("Beyond(%d, %d, %d) = %v, want %v", c.dist, c.limit, c.slack, got, c.want)
		}
	}
}
