package grid

import (
	"slices"
	"testing"
)

func TestSpaceEdgeAndNearest(t *testing.T) {
	t.Parallel()
	s := Space{At: Square{5, 5}, Side: 2}
	for d, want := range map[Direction]Square{
		{Dx: 1}: {6, 5}, {Dx: -1}: {5, 5}, {Dy: 1}: {5, 6}, {Dy: -1}: {5, 5},
		{Dx: 1, Dy: 1}: {6, 6}, {Dx: -1, Dy: 1}: {5, 6},
	} {
		if got := s.Edge(d); got != want {
			t.Errorf("Edge(%v) = %v, want %v", d, got, want)
		}
	}
	if got := (Space{At: Square{0, 0}, Side: 4}).Edge(Direction{Dx: 1}); got != (Square{3, 1}) {
		t.Errorf("the edge of a side of 4 = %v, want (3, 1)", got)
	}
	if got := s.Nearest(Square{9, 2}); got != (Square{6, 5}) {
		t.Errorf("Nearest = %v, want (6, 5)", got)
	}
}

func TestSpaceAreaFromALargeCasterStartsAtTheFarEdge(t *testing.T) {
	t.Parallel()
	cone := Area{Shape: ShapeCone, SizeFt: 15}
	s := Space{At: Square{5, 5}, Side: 2}
	got := cone.FromSpace(s, Direction{Dx: 1})
	if !slices.Equal(got, cone.FromCaster(Square{6, 5}, Direction{Dx: 1})) {
		t.Errorf("FromSpace = %v", got)
	}
	if slices.ContainsFunc(got, s.Has) || !slices.Contains(got, Square{7, 5}) {
		t.Errorf("the cone %v starts past the caster's edge", got)
	}
}

func TestSpaceAreaOfOneSquareIsTheCastersSquare(t *testing.T) {
	t.Parallel()
	at := Square{8, 8}
	one := Space{At: at, Side: 1}
	for _, a := range []Area{{Shape: ShapeSphere, SizeFt: 15}, {Shape: ShapeCube, SizeFt: 10}, {Shape: ShapeCone, SizeFt: 15}} {
		if !slices.Equal(a.AroundSpace(one), a.FromPoint(at)) {
			t.Errorf("AroundSpace of one square, %v", a)
		}
		if !slices.Equal(a.FromSpace(one, Direction{Dx: -1, Dy: 1}), a.FromCaster(at, Direction{Dx: -1, Dy: 1})) {
			t.Errorf("FromSpace of one square, %v", a)
		}
	}
}

func TestSpaceAreaAroundALargeCasterHasNoDoubles(t *testing.T) {
	t.Parallel()
	sphere := Area{Shape: ShapeSphere, SizeFt: 5}
	got := sphere.AroundSpace(Space{At: Square{5, 5}, Side: 2})
	want := []Square{{5, 4}, {6, 4}, {4, 5}, {5, 5}, {6, 5}, {7, 5}, {4, 6}, {5, 6}, {6, 6}, {7, 6}, {5, 7}, {6, 7}}
	if !slices.Equal(got, want) {
		t.Errorf("AroundSpace = %v, want %v", got, want)
	}
}
