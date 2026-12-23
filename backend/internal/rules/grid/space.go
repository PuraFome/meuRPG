package grid

// The space of a creature on the grid: a square block of squares, 1 up to
// Medium, 2 by 2 for Large, 3 for Huge and 4 for Gargantuan (SRD 5.1,
// "Creature Size"). The stored square of a creature is the top-left one.

// Side is the side, in squares, of the space a creature of the size takes. The
// zero value counts as Medium.
func (s Size) Side() int { return max(s.rank()-int(SizeMedium), 0) + 1 }

// Space is the squares a creature takes: Side by Side squares from At, its
// top-left one, to the east and south. A Side of 0 counts as 1. A Space is a
// Set.
type Space struct {
	At   Square
	Side int
}

// SpaceOf is the space of a creature of the size whose stored square is at.
func SpaceOf(at Square, size Size) Space { return Space{At: at, Side: size.Side()} }

func (s Space) side() int { return max(s.Side, 1) }

// Squares are the squares of the space in reading order (row by row).
func (s Space) Squares() []Square {
	n := s.side()
	out := make([]Square, 0, n*n)
	for row := s.At.Row; row < s.At.Row+n; row++ {
		for col := s.At.Col; col < s.At.Col+n; col++ {
			out = append(out, Square{col, row})
		}
	}
	return out
}

// Has says whether the square is in the space.
func (s Space) Has(sq Square) bool {
	n := s.side()
	return sq.Col >= s.At.Col && sq.Col < s.At.Col+n && sq.Row >= s.At.Row && sq.Row < s.At.Row+n
}

// Overlaps says whether the two spaces share a square.
func (s Space) Overlaps(o Space) bool {
	dc, dr := Gap(s, o)
	return dc == 0 && dr == 0
}

// MoveTo is the space with its stored square on at.
func (s Space) MoveTo(at Square) Space {
	s.At = at
	return s
}

// Gap is the signed offset from a to b between their nearest squares, 0 on an
// axis where they share a column or a row. Between two one-square spaces it is
// b less a.
func Gap(a, b Space) (dc, dr int) {
	return axisGap(a.At.Col, a.side(), b.At.Col, b.side()), axisGap(a.At.Row, a.side(), b.At.Row, b.side())
}

// axisGap is Gap on one axis, for the stretches of an and bn squares that start
// at a and b.
func axisGap(a, an, b, bn int) int {
	if d := b - (a + an - 1); d > 0 {
		return d
	}
	if d := b + bn - 1 - a; d < 0 {
		return d
	}
	return 0
}

// SpaceRangeSquares is RangeSquares between the nearest squares of two spaces.
func SpaceRangeSquares(a, b Space) int {
	dc, dr := Gap(a, b)
	return RangeSquares(Square{}, Square{dc, dr})
}

// SpaceRangeFt is SpaceRangeSquares in feet.
func SpaceRangeFt(a, b Space) int { return SpaceRangeSquares(a, b) * FeetPerSquare }

// Fits says whether a creature can stand with this space: every square of it
// is on the grid and Standable.
func (t Terrain) Fits(s Space) bool {
	for _, sq := range s.Squares() {
		if !t.Standable(sq) {
			return false
		}
	}
	return true
}

// SpaceLeavesReach is LeavesReach for a mover of the given side, whose stored
// square goes from from to to, and a reactor's space: the mover is in reach
// while SpaceRangeFt between the two is at most reachFt. LastInReach is the
// mover's stored square at the last step in reach.
func SpaceLeavesReach(from, to Square, side int, reactor Space, reachFt int) Reaction {
	mover := Space{Side: side}
	inside := func(at Square) bool { return SpaceRangeFt(reactor, mover.MoveTo(at)) <= reachFt }
	if inside(to) || !nearReach(from, to, mover.side(), reactor, reachFt) {
		return Reaction{}
	}
	var last Square
	found := inside(from)
	if found {
		last = from
	}
	for _, s := range Line(from, to) {
		if inside(s.Square) {
			last, found = s.Square, true
		}
	}
	return Reaction{Leaves: found, LastInReach: last}
}

// nearReach says whether the box of the line's two ends holds a stored square
// from which a mover of the side can be in reach: the line stays within that
// box, so when it does not, the line (the cost of a move's whole length) is not
// walked.
func nearReach(from, to Square, side int, reactor Space, reachFt int) bool {
	reach := reachFt / FeetPerSquare
	low, high := side-1+reach, reactor.side()-1+reach
	return max(from.Col, to.Col) >= reactor.At.Col-low && min(from.Col, to.Col) <= reactor.At.Col+high &&
		max(from.Row, to.Row) >= reactor.At.Row-low && min(from.Row, to.Row) <= reactor.At.Row+high
}

// SpaceCover is the cover the target's space has against an attack from the
// attacker's: the LEAST cover among the lines from each square of one to each
// square of the other, each judged as CoverBetween says. The squares of either
// space never count as a creature in between. Spaces that overlap give no
// cover.
func (t Terrain) SpaceCover(attacker, target Space, creatures Set) Cover {
	if attacker.Overlaps(target) {
		return CoverNone
	}
	other := func(sq Square) bool { return inSet(creatures, sq) && !attacker.Has(sq) && !target.Has(sq) }
	best := CoverTotal
	targets := target.Squares()
	for _, from := range attacker.Squares() {
		for _, to := range targets {
			best = min(best, t.lineCover(from, to, other))
			if best == CoverNone {
				return best
			}
		}
	}
	return best
}
