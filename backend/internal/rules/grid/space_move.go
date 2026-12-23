package grid

import "slices"

// What the space of a moving creature (Mover.Side) does at each step of a
// move. A one-square mover is the case of side 1.

// space is the space the mover takes when its stored square is at.
func (m Mover) space(at Square) Space { return Space{At: at, Side: m.Side} }

// maySqueeze is the one place that decides whether a mover squeezes.
func (m Mover) maySqueeze() bool { return m.Squeezes && m.Side > 1 }

// stride is one step of a move: the line's step of the stored square, the
// space before and after it, and the squares it newly takes, in reading order:
// what the step opens, costs and enters.
type stride struct {
	Step
	before, after Space
	entered       []Square
}

// stride is the step that takes the stored square from at along s. Its entered
// squares are written into buf.
func (m Mover) stride(at Square, s Step, buf []Square) stride {
	st := stride{Step: s, before: m.space(at), after: m.space(s.Square), entered: buf[:0]}
	n := st.after.side()
	for i := range n * n {
		if sq := st.after.square(i); !st.before.Has(sq) {
			st.entered = append(st.entered, sq)
		}
	}
	return st
}

// footing is how the mover stands: with its whole space (the zero value), or
// squeezed, and then the blocks one square smaller (Space.block) it can be in,
// which is where the next step starts from.
type footing struct {
	squeezed bool
	blocks   uint8 // a bit for each
}

// everyBlock is the footing bits of all the blocks of a space.
const everyBlock = 1<<blocksPerSpace - 1

// has says whether the mover can be in block i of its space: any of them when
// it is not squeezed.
func (f footing) has(i int) bool { return !f.squeezed || f.blocks&(1<<i) != 0 }

// tread is a step judged: why it cannot be taken, and what taking it does.
// For a step that ends squeezed, after holds only the squares that are no
// solid ground, and entered only the newly taken ones of those.
type tread struct {
	stride
	by       StopReason
	hit      Square // the square that keeps the step from being taken
	occupied bool
	// met are the creatures charged once up to this step (charge).
	met     []uint16
	footing footing
}

// pace is a mover on its way along a line.
type pace struct {
	t   Terrain
	occ Occupants
	m   Mover
	at  Square
	footing
	buf []Square // the squares the current step newly enters
	cur tread    // the step being judged
	met []uint16 // the creatures charged once by the steps taken
}

// pace starts the mover on the way from from.
func (t Terrain) pace(from Square, occ Occupants, m Mover) pace {
	n := m.space(from).side()
	p := pace{t: t, occ: occ, m: m, at: from, buf: make([]Square, 0, n*n)}
	if m.maySqueeze() {
		p.footing = t.startFooting(m.space(from))
	}
	return p
}

// startFooting is how a mover that squeezes stands where it starts: squeezed
// when its space has a solid square. The stored square does not say which
// block a squeezed creature is in, so a move starts from any block free of
// solid ground; with none, from any block at all, so that it can walk out.
func (t Terrain) startFooting(s Space) footing {
	if t.clear(s) {
		return footing{}
	}
	f := footing{squeezed: true}
	for i := range blocksPerSpace {
		if t.clear(s.block(i)) {
			f.blocks |= 1 << i
		}
	}
	if f.blocks == 0 {
		f.blocks = everyBlock
	}
	return f
}

// clear says whether no square of the space blocks movement.
func (t Terrain) clear(s Space) bool { return s.offWhere(t.solid) == 0 }

// take moves the mover along a step judged good.
func (p *pace) take(tr *tread) { p.at, p.footing, p.met = tr.Square, tr.footing, tr.met }

// tread judges the next step of the line. A space with no solid square is
// judged as a whole mover's is; else the mover, if it squeezes, takes the step
// squeezed. A creature in the way refuses it either way.
func (p *pace) tread(s Step) *tread {
	tr := &p.cur
	if p.m.Side <= 1 {
		p.one(s)
		return tr
	}
	*tr = tread{stride: p.m.stride(p.at, s, p.buf)}
	judged := tr.entered
	if p.squeezed { // it did not use all of the space it stood in
		judged = tr.after.Squares()
	}
	if i := slices.IndexFunc(judged, p.t.solid); i >= 0 {
		p.squeeze(tr, judged[i])
	} else if p.slipsThrough(tr.stride) {
		tr.hit, tr.by = s.Square, StopWall
	}
	if tr.by == StopNone {
		p.meet(tr)
	}
	return tr
}

// squeeze judges a step whose space has a solid square, first: it is taken
// squeezed when a block free of solid ground is reached from a block of the
// step before, in a space all on the grid that is not pinched.
func (p *pace) squeeze(tr *tread, first Square) {
	var blocks uint8
	off := tr.after.offWhere(p.t.solid)
	if p.m.maySqueeze() && p.t.onGrid(tr.after) && !tr.after.pinched(off) {
		for i := range blocksPerSpace {
			if b := tr.after.block(i); p.reaches(tr.before, b) && p.t.clear(b) {
				blocks |= 1 << i
			}
		}
	}
	if blocks == 0 {
		p.refuse(tr, first)
		return
	}
	tr.footing = footing{squeezed: true, blocks: blocks}
	tr.after.off = off
	tr.entered = slices.DeleteFunc(tr.entered, p.t.solid)
}

// refuse says why a step with a solid square, first, and no block to take is
// refused: a locked door, for a mover that squeezes, in a block it reaches and
// that only doors close; else what the first square is.
func (p *pace) refuse(tr *tread, first Square) {
	tr.hit, tr.by = first, p.t.blockedBy(first)
	if !p.m.maySqueeze() || !p.t.onGrid(tr.after) { // no door gives room over the edge
		return
	}
	for i := range blocksPerSpace {
		b := tr.after.block(i)
		if !p.reaches(tr.before, b) || b.Any(p.t.solidGround) {
			continue
		}
		squares := b.Squares()
		if j := slices.IndexFunc(squares, func(sq Square) bool { return p.t.door(sq) == DoorLocked }); j >= 0 {
			tr.by, tr.hit = StopLocked, squares[j]
			return
		}
	}
}

// meet judges who stands on the squares the step newly takes.
func (p *pace) meet(tr *tread) {
	met := false
	for _, sq := range tr.entered {
		o, ok := occupantAt(p.occ, sq)
		if ok && !p.m.passes(o) {
			tr.by = StopOccupied
		}
		met = met || ok
	}
	tr.met = p.met
	if met { // what costs is asked only where somebody stands
		tr.occupied, tr.met = charge(p.occ, tr.entered, p.met)
	}
}

// one is whole for a one-square mover, without the lists a bigger space needs.
func (p *pace) one(s Step) {
	p.buf = append(p.buf[:0], s.Square)
	tr := &p.cur
	// Field by field: clearing the whole tread costs as much as judging it.
	tr.Step, tr.after.At, tr.entered = s, s.Square, p.buf
	tr.occupied, tr.by = p.t.oneStep(s, p.occ, p.m)
	tr.hit, tr.met = s.Square, p.met
	if tr.occupied {
		tr.occupied, tr.met = charge(p.occ, tr.entered, p.met)
	}
}

// oneStep says whether a creature is met on the step of a one-square mover, and
// why it cannot take the step, or StopNone.
func (t Terrain) oneStep(s Step, occ Occupants, m Mover) (occupied bool, by StopReason) {
	if t.solid(s.Square) {
		return false, t.blockedBy(s.Square)
	}
	if s.Corner && t.squeezes(s.SideA) && t.squeezes(s.SideB) {
		return false, StopWall
	}
	o, ok := occupantAt(occ, s.Square)
	if ok && !m.passes(o) {
		return true, StopOccupied
	}
	return ok, StopNone
}

// slipsThrough says whether a squeezed mover steps out to a whole space
// between two squares that close a corner: no block of the new space is
// reached. A space that is not squeezed enters both squares beside its leading
// corner, so it needs no rule of its own.
func (p *pace) slipsThrough(st stride) bool {
	if !p.squeezed {
		return false
	}
	for i := range blocksPerSpace {
		if p.reaches(st.before, st.after.block(i)) {
			return false
		}
	}
	return true
}

// reaches says whether the block is one square away at most, on each axis,
// from a block the mover can be in, without slipping between two squares that
// both close a corner.
func (p *pace) reaches(before, b Space) bool {
	for i := range blocksPerSpace {
		if !p.has(i) {
			continue
		}
		a := before.block(i)
		dc, dr := b.At.Col-a.At.Col, b.At.Row-a.At.Row
		if max(dc, -dc, dr, -dr) <= 1 && !p.t.slips(a, dc, dr) {
			return true
		}
	}
	return false
}

// slips says whether shifting the block by one square on each axis goes
// between two squares that both close the corner it crosses.
func (t Terrain) slips(b Space, dc, dr int) bool {
	if dc == 0 || dr == 0 {
		return false
	}
	lead := b.At
	if dc > 0 {
		lead.Col += b.side() - 1
	}
	if dr > 0 {
		lead.Row += b.side() - 1
	}
	return t.squeezes(Square{lead.Col + dc, lead.Row}) && t.squeezes(Square{lead.Col, lead.Row + dr})
}

// treadExtraDFt is what a step costs on top of the line: extraDFt for the
// squares it newly takes, and 5 ft more when squeezed (SRD 5.1: the extras add
// up).
func (t Terrain) treadExtraDFt(tr *tread, m Mover) int {
	extra := t.extraDFt(tr.entered, tr.occupied, m)
	if tr.footing.squeezed {
		extra += DFtPerSquare
	}
	return extra
}

// opened appends to the list the closed doors among the squares a step newly
// takes.
func (t Terrain) opened(list []Square, entered []Square) []Square {
	for _, sq := range entered {
		if t.door(sq) == DoorClosed {
			list = appendNew(list, sq)
		}
	}
	return list
}

// openedUnder is opened for every square the space holds: a bigger mover also
// opens the shut doors it already stood over.
func (t Terrain) openedUnder(list []Square, s Space) []Square {
	for i := range s.side() * s.side() {
		if sq := s.square(i); s.holds(i) && t.door(sq) == DoorClosed {
			list = appendNew(list, sq)
		}
	}
	return list
}

// appendNew appends the square when the list does not hold it yet.
func appendNew(list []Square, sq Square) []Square {
	if slices.Contains(list, sq) {
		return list
	}
	return append(list, sq)
}

// endBlock says why the mover cannot end its move with the space, or StopNone,
// and whether it ends squeezed: it stands squeezed and the space has a solid
// square and a block free of them. Then the other squares are judged, else all
// of the space, a closed door aside. The squares it started on count as any
// other.
func (t Terrain) endBlock(s Space, squeezed bool, occ Occupants, m Mover) (bool, StopReason) {
	if squeezed {
		if held, room := t.stand(s, t.solid); room == RoomSqueezed {
			return true, t.blockIn(held, occ, m, true)
		}
	}
	return false, t.blockIn(s, occ, m, true)
}

// SqueezedAt says whether a mover whose move ended with its stored square on at
// is squeezed there: it squeezes, and the terrain lets it stand there only so.
// It is Move.Squeezed for where a MoveUntil ended.
func (t Terrain) SqueezedAt(at Square, m Mover) bool {
	if !m.maySqueeze() {
		return false
	}
	_, room := t.stand(m.space(at), t.solid)
	return room == RoomSqueezed
}

// mostSurface is the surface most of the squares a bigger mover holds after a
// step have, as of reads each: the floor wins a tie, and water wins over
// climb. A one-square mover has its square's.
func mostSurface(tr *tread, of func(Square) Surface) Surface {
	n := tr.after.side()
	if n == 1 {
		return of(tr.after.At)
	}
	var floor int
	var other surfaceCount
	for i := range n * n {
		if !tr.after.holds(i) {
			continue
		}
		sf := of(tr.after.square(i))
		if sf == SurfaceFloor {
			floor++
		}
		other.add(sf)
	}
	return commonest(floor, other)
}

// SurfaceOn is the surface most of the squares have, as of reads each, by the
// rule of a move: the floor wins a tie, water wins over climb, and no square at
// all is floor.
func SurfaceOn(squares []Square, of func(Square) Surface) Surface {
	var floor int
	var other surfaceCount
	for _, sq := range squares {
		sf := of(sq)
		if sf == SurfaceFloor {
			floor++
		}
		other.add(sf)
	}
	return commonest(floor, other)
}

// commonest picks the surface from the count of each.
func commonest(floor int, other surfaceCount) Surface {
	switch {
	case floor >= other.water && floor >= other.climb:
		return SurfaceFloor
	case other.water >= other.climb:
		return SurfaceWater
	}
	return SurfaceClimb
}

// surfaceUnder is the surface the mover is on after a step, which says the
// speed it moves at.
func (t Terrain) surfaceUnder(tr *tread) Surface {
	if t.Surface == nil {
		return SurfaceFloor
	}
	return mostSurface(tr, func(sq Square) Surface { return t.Surface.Get(sq.Col, sq.Row) })
}

// unpaidUnder is the surface of a step when it makes the mover swim or climb
// at the extra cost (unpaidSurface).
func (t Terrain) unpaidUnder(tr *tread, m Mover) Surface {
	if t.Surface == nil {
		return SurfaceFloor
	}
	return mostSurface(tr, func(sq Square) Surface { return t.unpaidSurface(sq, m) })
}
