package settling

import "testing"

func TestAReadIsOfTheCombatFoundOnlyAtTheSameRevision(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name        string
		read, found At
		same        bool
	}{
		{"the combat that was read", At{"e", 2}, At{"e", 2}, true},
		{"the combat changed", At{"e", 1}, At{"e", 2}, false},
		{"the combat ended", At{"e", 2}, At{}, false},
		{"another combat", At{"d", 2}, At{"e", 2}, false},
		{"no combat", At{}, At{}, true},
		{"a combat begun since the read", At{}, At{"e", 2}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := &Read[int]{Combat: c.read}
			r.Found(c.found)
			if got := r.Same(); got != c.same {
				t.Errorf("Same() = %v, want %v", got, c.same)
			}
		})
	}
}

func TestAReadNotYetComparedAndASpentOne(t *testing.T) {
	t.Parallel()
	r := &Read[int]{}
	ctx := With(t.Context(), r)
	if Of[int](ctx) != r || r.Same() {
		t.Errorf("a new read = %v, same %v; want the read, not the same as anything", Of[int](ctx), r.Same())
	}
	r.Spend()
	if Of[int](ctx) != nil {
		t.Error("Of() of a spent read is not nil")
	}
	Of[int](ctx).Spend() // nothing to spend
}
