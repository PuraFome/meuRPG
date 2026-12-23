package grid

import "slices"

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

// SquaresAt are the squares of a space of this side with its stored square on
// each of at, in that order.
func (s Space) SquaresAt(at ...Square) []Square {
	var out []Square
	for _, sq := range at {
		out = append(out, s.MoveTo(sq).Squares()...)
	}
	return out
}

// AnyPair says whether ok holds from some square of a to some square of b. Two
// one-square spaces ask it once.
func AnyPair(a, b Space, ok func(from, to Square) bool) bool {
	to := b.Squares()
	return slices.ContainsFunc(a.Squares(), func(from Square) bool {
		return slices.ContainsFunc(to, func(sq Square) bool { return ok(from, sq) })
	})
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

// Room says whether a creature has room for its space somewhere.
type Room uint8

// The answers of RoomFor.
const (
	// RoomNone: there is no room, not even squeezing.
	RoomNone Room = iota
	// RoomSqueezed: the space is not free, but a block one square smaller inside it is.
	RoomSqueezed
	// RoomFree: the whole space is free.
	RoomFree
)

// Whole is the space with every square of its block.
func (s Space) Whole() Space { return s }

// Stand is the space as a creature stands in it on the terrain.
func (t Terrain) Stand(s Space) (Space, Room) { return s, RoomNone }

// RoomFor is the room the mover has with the space: it is free when every
// square of it is on the grid and Standable and holds no creature the mover
// may not end with. A bigger space that is not free is squeezed into when a
// block one square smaller inside it is free by the same test (SRD 5.1,
// "Squeezing into a Smaller Space"); whether the mover may is Mover.Squeezes,
// which RoomFor does not read. The reason says what keeps the space from being
// free, the first such square in reading order, and is StopNone for RoomFree.
//
// This is the answer to whether a creature can be put somewhere. A move ends
// by the same test except that it opens a closed door instead of being kept
// out by it.
func (t Terrain) RoomFor(s Space, occ Occupants, m Mover) (Room, StopReason) {
	by := t.blockIn(s, occ, m, false)
	if by == StopNone {
		return RoomFree, StopNone
	}
	if s.side() > 1 {
		for i := range blocksPerSpace {
			if t.blockIn(s.block(i), occ, m, false) == StopNone {
				return RoomSqueezed, by
			}
		}
	}
	return RoomNone, by
}

// blockIn says why the space is not free for the mover, or StopNone: its first
// square in reading order that keeps the mover out, by terrain or by a
// creature it may not end with. opens says the mover opens closed doors.
func (t Terrain) blockIn(s Space, occ Occupants, m Mover, opens bool) StopReason {
	n := s.side()
	for row := s.At.Row; row < s.At.Row+n; row++ {
		for col := s.At.Col; col < s.At.Col+n; col++ {
			sq := Square{col, row}
			if t.solid(sq) || (!opens && !t.Standable(sq)) {
				return t.blockedBy(sq)
			}
			if o, ok := occupantAt(occ, sq); ok && !m.canEnd(o) {
				return StopOccupied
			}
		}
	}
	return StopNone
}

// blocksPerSpace is how many blocks one square smaller a space holds: one in
// each of its corners.
const blocksPerSpace = 4

// block is the block one square smaller in one corner of the space, counted in
// reading order. The space has a Side above 1.
func (s Space) block(i int) Space {
	return Space{At: Square{s.At.Col + i%2, s.At.Row + i/2}, Side: s.side() - 1}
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
// cover, since a line from a square to itself crosses nothing.
func (t Terrain) SpaceCover(attacker, target Space, creatures Set) Cover {
	other := func(sq Square) bool { return inSet(creatures, sq) && !attacker.Has(sq) && !target.Has(sq) }
	best := CoverTotal
	n, k := attacker.side(), target.side()
	for i := range n * n {
		from := Square{attacker.At.Col + i%n, attacker.At.Row + i/n}
		for j := range k * k {
			best = min(best, t.lineCover(from, Square{target.At.Col + j%k, target.At.Row + j/k}, other))
			if best == CoverNone {
				return best
			}
		}
	}
	return best
}

// Nearest is the square of the space nearest to sq: sq itself when the space has it.
func (s Space) Nearest(sq Square) Square {
	n := s.side()
	return Square{min(max(sq.Col, s.At.Col), s.At.Col+n-1), min(max(sq.Row, s.At.Row), s.At.Row+n-1)}
}

// middleOfEdge halves an edge: its middle is half its length along it.
const middleOfEdge = 2

// Edge is the square of the space an area that goes toward d starts from: the
// middle of the edge on that side for a straight direction (the top or left one
// of the two middles of an even side), the corner for a diagonal one.
func (s Space) Edge(d Direction) Square {
	n := s.side()
	on := func(dir int) int {
		switch {
		case dir > 0:
			return n - 1
		case dir < 0:
			return 0
		}
		return (n - 1) / middleOfEdge
	}
	return Square{s.At.Col + on(d.Dx), s.At.Row + on(d.Dy)}
}

// SeeingSquares are the squares of the space that a creature sees and senses from: those joined to its stored square
// inside the space, by steps across an edge, over squares that are no wall for sight (a wall, a closed, locked or secret
// door, off the grid). With the stored square such a wall, the first other square in reading order starts; with all of
// them walls, the stored square alone, as for a space of one square.
func (t Terrain) SeeingSquares(s Space) []Square {
	if s.side() == 1 {
		return []Square{s.At}
	}
	all := s.Squares()
	free := func(sq Square) bool { return !t.wall(sq) }
	start := slices.IndexFunc(all, free)
	if start < 0 {
		return all[:1]
	}
	out := []Square{all[start]}
	for i := 0; i < len(out); i++ {
		at := out[i]
		for _, sq := range []Square{{at.Col + 1, at.Row}, {at.Col - 1, at.Row}, {at.Col, at.Row + 1}, {at.Col, at.Row - 1}} {
			if s.Has(sq) && free(sq) && !slices.Contains(out, sq) {
				out = append(out, sq)
			}
		}
	}
	return out
}

// SpaceWithin says whether the nearest squares of the two spaces are within the
// radius, in squares, center to center in a straight line.
func SpaceWithin(a, b Space, radius int) bool {
	dc, dr := Gap(a, b)
	return dc*dc+dr*dr <= radius*radius
}
