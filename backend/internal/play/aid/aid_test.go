package aid

import "testing"

func TestRaise(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                string
		before, amount      int32
		wantBonus, wantRose int32
	}{
		{"first Aid", 0, 5, 5, 5},
		{"a stronger Aid over a weaker one adds only the difference", 5, 10, 10, 5},
		{"a weaker Aid over a stronger one changes nothing", 10, 5, 10, 0},
		{"the same Aid again changes nothing", 5, 5, 5, 0},
	} {
		bonus, rose := Raise(tc.before, tc.amount)
		if bonus != tc.wantBonus || rose != tc.wantRose {
			t.Errorf("%s: Raise(%d, %d) = (%d, %d), want (%d, %d)", tc.name, tc.before, tc.amount, bonus, rose, tc.wantBonus, tc.wantRose)
		}
	}
}

func TestEnd(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name                 string
		hp, maxBefore, bonus int32
		wantHP, wantMaxAfter int32
	}{
		{"full hit points are cut to the old maximum", 25, 25, 5, 20, 20},
		{"hit points below the new maximum stay", 12, 25, 5, 12, 20},
		{"the cut never takes the last hit point", 10, 5, 5, 1, 1},
		{"a target at 0 stays at 0", 0, 25, 5, 0, 20},
		{"the maximum never falls below 1", 3, 4, 10, 1, 1},
	} {
		hp, mx := End(tc.hp, tc.maxBefore, tc.bonus)
		if hp != tc.wantHP || mx != tc.wantMaxAfter {
			t.Errorf("%s: End(%d, %d, %d) = (%d, %d), want (%d, %d)", tc.name, tc.hp, tc.maxBefore, tc.bonus, hp, mx, tc.wantHP, tc.wantMaxAfter)
		}
	}
}

func TestLeft(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		bonus  int32
		others []int32
		want   int32
	}{
		{"no other Aid: all of it goes", 10, nil, 0},
		{"a weaker one still on the target is what stays", 10, []int32{5}, 5},
		{"the strongest of several stays", 15, []int32{5, 10}, 10},
		{"never more than the bonus the target has", 5, []int32{10}, 5},
		{"a bonus already gone stays gone", 0, []int32{5}, 0},
	} {
		if got := Left(tc.bonus, tc.others); got != tc.want {
			t.Errorf("%s: Left(%d, %v) = %d, want %d", tc.name, tc.bonus, tc.others, got, tc.want)
		}
	}
}
