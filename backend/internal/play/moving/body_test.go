package moving

import "testing"

func TestAProneCreatureMustStandUpFirstUnlessTheMasterAsks(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		body         Body
		master, want bool
	}{
		"standing":            {body: Body{WalkFt: 30}},
		"prone":               {body: Body{WalkFt: 30, Prone: true}, want: true},
		"prone in the air":    {body: Body{WalkFt: 30, FlyFt: 60, Prone: true}, want: true},
		"prone, the master's": {body: Body{WalkFt: 30, Prone: true}, master: true},
	} {
		if got := tc.body.MustStandUpFirst(tc.master); got != tc.want {
			t.Errorf("%s: MustStandUpFirst = %v, want %v", name, got, tc.want)
		}
	}
}

func TestOnlyACrawlingCreaturePaysTwiceForAFoot(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		body Body
		want int
	}{
		"standing":         {body: Body{WalkFt: 30}, want: 1},
		"prone":            {body: Body{WalkFt: 30, Prone: true}, want: 2},
		"prone in the air": {body: Body{WalkFt: 30, FlyFt: 60, Prone: true}, want: 1},
	} {
		if got := tc.body.CrawlFactor(); got != tc.want {
			t.Errorf("%s: CrawlFactor = %d, want %d", name, got, tc.want)
		}
	}
}
