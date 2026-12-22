package settling

import "testing"

func TestAReadIsOfTheCombatFound(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		read, found At
		sighted     bool // the answer with a sight, which holds the revision too
		unsighted   bool
	}{
		{"the combat that was read", At{"e", 2}, At{"e", 2}, true, true},
		{"the combat changed", At{"e", 1}, At{"e", 2}, false, true},
		{"the combat ended", At{"e", 2}, At{}, false, false},
		{"another combat", At{"d", 2}, At{"e", 2}, false, false},
		{"no combat", At{}, At{}, true, true},
		{"a combat begun since the read", At{}, At{"e", 2}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := &Read[int]{Combat: c.read}
			r.Found(c.found)
			if got := r.Same(true); got != c.sighted {
				t.Errorf("Same(true) = %v, want %v", got, c.sighted)
			}
			if got := r.Same(false); got != c.unsighted {
				t.Errorf("Same(false) = %v, want %v", got, c.unsighted)
			}
		})
	}
}

func TestAReadNotYetComparedAndASpentOne(t *testing.T) {
	t.Parallel()
	r := &Read[int]{}
	ctx := With(t.Context(), r)
	if Of[int](ctx) != r || r.Same(false) {
		t.Errorf("a new read = %v, same %v; want the read, not the same as anything", Of[int](ctx), r.Same(false))
	}
	r.Spend()
	if Of[int](ctx) != nil {
		t.Error("Of() of a spent read is not nil")
	}
	Of[int](ctx).Spend() // nothing to spend
}
