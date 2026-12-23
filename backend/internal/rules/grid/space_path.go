package grid

import "slices"

// What an area that stays on the map reads of a space: it is in the area when any of its squares is, and a space that
// travels takes all of them along (SRD 5.1, "Areas of Effect").

// Any says whether ok holds for some square of the space.
func (s Space) Any(ok func(Square) bool) bool { return slices.ContainsFunc(s.Squares(), ok) }

// On are the squares of the space that are on g. A grid with no size keeps them all.
func (s Space) On(g Grid) []Square {
	if g.Columns <= 0 || g.Rows <= 0 {
		return s.Squares()
	}
	return slices.DeleteFunc(s.Squares(), func(sq Square) bool { return !g.Contains(sq) })
}

// Enters says whether the space came to hold a square in, its stored square going from from (nil: it was not on the
// map) through each of path.
func (s Space) Enters(from *Square, path []Square, in func(Square) bool) bool {
	prev := from
	for _, sq := range path {
		if s.MoveTo(sq).Any(in) && (prev == nil || !s.MoveTo(*prev).Any(in)) {
			return true
		}
		prev = &sq
	}
	return false
}

// Crossed is the number of steps of the straight line from from to the last square of path on which the space holds a
// square in, 0 with no line to walk. A step counts once, whatever number of its squares are in.
func (s Space) Crossed(from *Square, path []Square, in func(Square) bool) int {
	if from == nil || len(path) == 0 {
		return 0
	}
	n := 0
	for _, sq := range LineSquares(*from, path[len(path)-1]) {
		if s.MoveTo(sq).Any(in) {
			n++
		}
	}
	return n
}

// PathSquares are the squares a creature goes through to to: the straight line from from for a walk, only the end for
// anything else (a jump, a push or a forced move put it there) and for a creature that was not on the map.
func PathSquares(from *Square, to Square, walk bool) []Square {
	if !walk || from == nil {
		return []Square{to}
	}
	return LineSquares(*from, to)
}

// LineSquares are the squares of the steps of Line.
func LineSquares(from, to Square) []Square {
	steps := Line(from, to)
	out := make([]Square, len(steps))
	for i, st := range steps {
		out[i] = st.Square
	}
	return out
}
