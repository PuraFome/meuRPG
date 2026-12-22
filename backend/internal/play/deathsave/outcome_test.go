package deathsave

import "testing"

func TestOutcomeOf(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		face, bonus int
		want        string
		failed      bool
	}{
		{20, 0, Revived, false},
		{1, 4, Critical, true},
		{10, 0, Success, false},
		{9, 0, Failure, true},
		{7, 3, Success, false},
	} {
		if got := OutcomeOf(c.face, c.bonus); got != c.want || Failed(got) != c.failed {
			t.Errorf("OutcomeOf(%d, %d) = %q, want %q", c.face, c.bonus, got, c.want)
		}
		if ToProto[OutcomeOf(c.face, c.bonus)] == 0 {
			t.Errorf("OutcomeOf(%d, %d) has no API value", c.face, c.bonus)
		}
	}
}
