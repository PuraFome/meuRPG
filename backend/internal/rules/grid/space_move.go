package grid

// What the space of a moving creature (Mover.Side) does at each step of a
// move. A one-square mover is the case of side 1.

// space is the space the mover takes when its stored square is at.
func (m Mover) space(at Square) Space { return Space{At: at, Side: m.Side} }

// stride is one step of a move: the line's step of the stored square, the
// space before and after it, and the squares it newly enters, in reading order.
type stride struct {
	Step
	before, after Space
	entered       []Square
}

// strideBuffer is room for the squares one step newly enters.
func (m Mover) strideBuffer() []Square {
	n := m.space(Square{}).side()
	return make([]Square, 0, n*n)
}

// stride is the step that takes the stored square from at along s. Its entered
// squares are written into buf.
func (m Mover) stride(at Square, s Step, buf []Square) stride {
	st := stride{Step: s, before: m.space(at), after: m.space(s.Square), entered: buf[:0]}
	n := st.after.side()
	for row := s.Square.Row; row < s.Square.Row+n; row++ {
		for col := s.Square.Col; col < s.Square.Col+n; col++ {
			if sq := (Square{col, row}); !st.before.Has(sq) {
				st.entered = append(st.entered, sq)
			}
		}
	}
	return st
}

// strideBlock says why a step cannot be taken, or StopNone, and the square that
// says it: the first newly entered square that blocks movement, else a squeeze.
func (t Terrain) strideBlock(st stride) (Square, StopReason) {
	for _, sq := range st.entered {
		if t.solid(sq) {
			return sq, t.blockedBy(sq)
		}
	}
	if st.Corner && t.squeezedCorner(st) {
		return st.Square, StopWall
	}
	return Square{}, StopNone
}

// squeezedCorner says whether a corner step squeezes for any square of the
// space: both squares beside its corner are outside the space before the step
// and close their side.
func (t Terrain) squeezedCorner(st stride) bool {
	for _, sq := range st.before.Squares() {
		dc, dr := sq.Col-st.before.At.Col, sq.Row-st.before.At.Row
		a := Square{st.SideA.Col + dc, st.SideA.Row + dr}
		b := Square{st.SideB.Col + dc, st.SideB.Row + dr}
		if !st.before.Has(a) && !st.before.Has(b) && t.squeezes(a) && t.squeezes(b) {
			return true
		}
	}
	return false
}

// meets says whether any of the squares holds a creature, and whether the mover
// can move through all of those that do.
func (m Mover) meets(occ Occupants, squares []Square) (occupied, passable bool) {
	passable = true
	for _, sq := range squares {
		if o, ok := occupantAt(occ, sq); ok {
			occupied = true
			passable = passable && m.passes(o)
		}
	}
	return occupied, passable
}

// endBlock says why the mover cannot end its move with the space, or StopNone:
// a square that blocks movement (off the grid too), or a creature it may not
// share a square with. The squares it started on count as any other.
func (t Terrain) endBlock(s Space, occ Occupants, m Mover) StopReason {
	for _, sq := range s.Squares() {
		if t.solid(sq) {
			return t.blockedBy(sq)
		}
		if o, ok := occupantAt(occ, sq); ok && !m.canEnd(o) {
			return StopOccupied
		}
	}
	return StopNone
}

// mostSurface is the surface most squares of the space have, as of reads each:
// the floor wins a tie, and water wins over climb.
func mostSurface(s Space, of func(Square) Surface) Surface {
	var floor int
	var other surfaceCount
	for _, sq := range s.Squares() {
		sf := of(sq)
		if sf == SurfaceFloor {
			floor++
		}
		other.add(sf)
	}
	switch {
	case floor >= other.water && floor >= other.climb:
		return SurfaceFloor
	case other.water >= other.climb:
		return SurfaceWater
	}
	return SurfaceClimb
}

// surfaceUnder is the surface the mover's space is on, which says the speed it
// moves at.
func (t Terrain) surfaceUnder(s Space) Surface {
	return mostSurface(s, func(sq Square) Surface { return t.Surface.Get(sq.Col, sq.Row) })
}

// unpaidUnder is the surface of the space when it makes the mover swim or climb
// at the extra cost (unpaidSurface).
func (t Terrain) unpaidUnder(s Space, m Mover) Surface {
	return mostSurface(s, func(sq Square) Surface { return t.unpaidSurface(sq, m) })
}

// doorsOpened are the closed doors the mover newly enters while its stored
// square goes from from over the squares of path, in order.
func (t Terrain) doorsOpened(from Square, path []Square, m Mover) []Square {
	var out []Square
	buf := m.strideBuffer()
	for _, at := range path {
		for _, sq := range m.stride(from, Step{Square: at}, buf).entered {
			if t.door(sq) == DoorClosed {
				out = append(out, sq)
			}
		}
		from = at
	}
	return out
}
