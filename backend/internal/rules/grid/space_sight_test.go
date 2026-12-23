package grid

import (
	"slices"
	"testing"
)

func TestSpaceSightSquaresAtAndAnyPair(t *testing.T) {
	t.Parallel()
	big := Space{Side: 2}
	if got := big.SquaresAt(Square{1, 1}, Square{5, 5}); len(got) != 8 || got[0] != (Square{1, 1}) || got[7] != (Square{6, 6}) {
		t.Errorf("SquaresAt = %v", got)
	}
	asked := 0
	if AnyPair(Space{}, Space{At: Square{3, 3}}, func(Square, Square) bool { asked++; return false }); asked != 1 {
		t.Errorf("two one-square spaces asked %d times", asked)
	}
	if !AnyPair(big, big.MoveTo(Square{5, 5}), func(a, b Square) bool { return a == Square{1, 1} && b == Square{6, 6} }) {
		t.Error("AnyPair misses the far pair")
	}
}

func TestSpaceSightSurfaceOn(t *testing.T) {
	t.Parallel()
	of := func(sq Square) Surface { return []Surface{SurfaceFloor, SurfaceWater, SurfaceClimb}[sq.Col] }
	on := func(cols ...int) []Square {
		return slices.Collect(func(yield func(Square) bool) {
			for _, c := range cols {
				if !yield(Square{Col: c}) {
					return
				}
			}
		})
	}
	for _, tc := range []struct {
		squares []Square
		want    Surface
	}{
		{nil, SurfaceFloor}, {on(0, 1), SurfaceFloor}, {on(0, 1, 1), SurfaceWater}, {on(1, 2), SurfaceWater}, {on(2, 2, 1), SurfaceClimb},
	} {
		if got := SurfaceOn(tc.squares, of); got != tc.want {
			t.Errorf("SurfaceOn(%v) = %v, want %v", tc.squares, got, tc.want)
		}
	}
}
