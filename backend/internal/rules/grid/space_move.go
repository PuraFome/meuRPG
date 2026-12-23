package grid

import "slices"

// What the space of a moving creature (Mover.Side) does at each step of a
// move. A one-square mover is the case of side 1.

// space is the space the mover takes when its stored square is at.
func (m Mover) space(at Square) Space { return Space{At: at, Side: m.Side} }

// maySqueeze is the one place that decides whether a mover squeezes.
func (m Mover) maySqueeze() bool { return m.Squeezes && m.Side > 1 }

// stride is one step of a move: the line's step of the stored square, the
// space before and after it, and the squares it newly enters, in reading order.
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
	for row := s.Square.Row; row < s.Square.Row+n; row++ {
		for col := s.Square.Col; col < s.Square.Col+n; col++ {
			if sq := (Square{col, row}); !st.before.Has(sq) {
				st.entered = append(st.entered, sq)
			}
		}
	}
	return st
}

// footing is how the mover stands: with its whole space (the zero value), or
// squeezed into one of its blocks (Space.block), a bit for each.
type footing struct {
	squeezed bool
	blocks   uint8 // every block it can be in: where the next step starts from
	used     uint8 // the cheapest of them: the squares it has stood on and paid for
}

// anyBlock is squeezed into whichever block of the space.
var anyBlock = footing{squeezed: true, blocks: 1<<blocksPerSpace - 1, used: 1<<blocksPerSpace - 1}

// has says whether the mover can be in block i of its space: any of them when
// it is not squeezed.
func (f footing) has(i int) bool { return !f.squeezed || f.blocks&(1<<i) != 0 }

// tread is a step judged: why it cannot be taken, and what taking it does.
type tread struct {
	stride
	by  StopReason
	hit Square // the square that keeps the step from being taken
	// gains are the squares the step newly takes: what opens and costs.
	gains []Square
	// under are the squares a squeezed mover stands on; nil for its whole space.
	under    []Square
	occupied bool
	// met are the creatures charged once up to this step (charge).
	met     []uint16
	footing footing
}

// pace is a mover on its way along a line.
type pace struct {
	t     Terrain
	occ   Occupants
	m     Mover
	start Space
	// stuck says a mover that squeezes started with no block of its space free:
	// whoever stands where it started never keeps it in.
	stuck  bool
	at, to Square
	footing
	buf []Square // the squares the current step newly enters
	cur tread    // the step being judged
	met []uint16 // the creatures charged once by the steps taken
}

// pace starts the mover on the way from from to to.
func (t Terrain) pace(from, to Square, occ Occupants, m Mover) pace {
	n := m.space(from).side()
	p := pace{t: t, occ: occ, m: m, start: m.space(from), at: from, to: to, buf: make([]Square, 0, n*n)}
	if m.maySqueeze() {
		p.footing, p.stuck = t.startFooting(p.start, occ, m)
	}
	return p
}

// startFooting is how a mover that squeezes stands where it starts: squeezed
// when its whole space is not free. The stored square does not say which block
// a squeezed creature is in, so a move starts from any free block; with none
// free (stuck), from any block at all, so that it can walk out.
func (t Terrain) startFooting(s Space, occ Occupants, m Mover) (f footing, stuck bool) {
	if t.blockIn(s, occ, m, true) == StopNone {
		return footing{}, false
	}
	f = footing{squeezed: true}
	for i := range blocksPerSpace {
		if t.blockIn(s.block(i), occ, m, true) == StopNone {
			f.blocks |= 1 << i
		}
	}
	if f.blocks == 0 {
		return anyBlock, true
	}
	f.used = f.blocks
	return f, false
}

// clear says whether no square of the space blocks movement.
func (t Terrain) clear(s Space) bool { return t.blockIn(s, nil, Mover{}, true) == StopNone }

// take moves the mover along a step judged good.
func (p *pace) take(tr *tread) { p.at, p.footing, p.met = tr.Square, tr.footing, tr.met }

// tread judges the next step of the line: with the whole space, and, for a
// mover that squeezes, squeezed when the whole space cannot take it or, on the
// destination, cannot end there.
func (p *pace) tread(s Step) *tread {
	tr := &p.cur
	if p.m.Side <= 1 {
		p.one(s)
		return tr
	}
	p.whole(p.m.stride(p.at, s, p.buf))
	if !p.m.maySqueeze() {
		return tr
	}
	last := s.Square == p.to
	if tr.by == StopNone && (!last || p.t.blockIn(tr.after, p.occ, p.m, true) == StopNone) {
		return tr
	}
	if squeezed, ok := p.squeeze(tr.stride, last); ok {
		*tr = squeezed
	} else if tr.by != StopNone {
		p.refuse(tr, last)
	}
	return tr
}

// refuse says why a step no block takes is refused: a locked door in a block it
// reaches, else a creature there. Otherwise the whole space's reason stands.
func (p *pace) refuse(tr *tread, last bool) {
	for i := range blocksPerSpace {
		b := tr.after.block(i)
		squares := b.Squares()
		if p.from(tr.before, b) == 0 || slices.ContainsFunc(squares, p.t.solidGround) {
			continue
		}
		if j := slices.IndexFunc(squares, func(sq Square) bool { return p.t.door(sq) == DoorLocked }); j >= 0 {
			tr.by, tr.hit = StopLocked, squares[j]
			return
		}
		if p.t.clear(b) && !p.usable(b, last) {
			tr.by = StopOccupied
		}
	}
}

// excused says whether whoever stands on the square cannot keep the mover in.
func (p *pace) excused(sq Square) bool { return p.stuck && p.start.Has(sq) }

// whole judges a step taken with the whole space. A mover that stood squeezed
// did not use all of it: all of the space is judged, and it has to be reached
// from where the mover stood.
func (p *pace) whole(st stride) {
	tr := &p.cur
	*tr = tread{stride: st, gains: st.entered}
	judged := st.entered
	if p.squeezed {
		judged = st.after.Squares()
		tr.gains = slices.DeleteFunc(st.after.Squares(), func(sq Square) bool { return p.stood(st.before, sq) })
	}
	if i := slices.IndexFunc(judged, p.t.solid); i >= 0 {
		tr.hit, tr.by = judged[i], p.t.blockedBy(judged[i])
		return
	}
	if p.slipsThrough(st) {
		tr.hit, tr.by = st.Square, StopWall
		return
	}
	met := false
	for _, sq := range judged {
		o, ok := occupantAt(p.occ, sq)
		if ok && !p.m.passes(o) && !p.excused(sq) {
			tr.by = StopOccupied
		}
		met = met || ok
	}
	tr.met = p.met
	if met { // what costs is asked only where somebody stands
		tr.occupied, tr.met = charge(p.occ, tr.gains, p.met)
	}
}

// one is whole for a one-square mover, without the lists a bigger space needs.
func (p *pace) one(s Step) {
	p.buf = append(p.buf[:0], s.Square)
	tr := &p.cur
	// Field by field: clearing the whole tread costs as much as judging it.
	tr.Step, tr.after.At, tr.entered, tr.gains = s, s.Square, p.buf, p.buf
	tr.occupied, tr.by = p.t.oneStep(s, p.occ, p.m)
	tr.hit, tr.met = s.Square, p.met
	if tr.occupied {
		tr.occupied, tr.met = charge(p.occ, tr.gains, p.met)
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

// slipsThrough says whether a step with the whole space of a bigger mover
// squeezes between two squares that close a corner: a squeezed mover no block
// of which gets to the new space. A space that is not squeezed enters both
// squares beside its leading corner, so it needs no rule of its own.
func (p *pace) slipsThrough(st stride) bool {
	if !p.squeezed {
		return false
	}
	for i := range blocksPerSpace {
		if p.from(st.before, st.after.block(i)) != 0 {
			return false
		}
	}
	return true
}

// stood says whether the mover used the square where it stands, with its space
// at before: any square of it, or of the blocks it stood in squeezed.
func (p *pace) stood(before Space, sq Square) bool {
	if !p.squeezed {
		return before.Has(sq)
	}
	for i := range blocksPerSpace {
		if p.used&(1<<i) != 0 && before.block(i).Has(sq) {
			return true
		}
	}
	return false
}

// late ranks a block reached only from blocks the mover has not paid for after
// any other (burden stays below it).
const late = 4

// squeeze judges a step taken squeezed, and says whether there is a block for
// it: one that is free, reached from a block of the step before. The mover can
// be in any of those; the step opens and costs what the cheapest of them do. A
// block reached only from a dearer block of the step before is paid with that
// block's squares.
func (p *pace) squeeze(st stride, last bool) (tread, bool) {
	tr := tread{stride: st, footing: footing{squeezed: true}}
	var from [blocksPerSpace]uint8
	best := 0
	for i := range blocksPerSpace {
		b := st.after.block(i)
		if from[i] = p.from(st.before, b); from[i] == 0 || !p.usable(b, last) {
			continue
		}
		tr.footing.blocks |= 1 << i
		cost := p.burden(st.before, b)
		if p.squeezed && from[i]&p.used == 0 {
			cost += late
		}
		switch {
		case tr.footing.used == 0 || cost < best:
			best, tr.footing.used = cost, 1<<i
		case cost == best:
			tr.footing.used |= 1 << i
		}
	}
	p.claim(&tr, from, best >= late)
	tr.occupied, tr.met = charge(p.occ, tr.gains, p.met)
	return tr, tr.footing.blocks != 0
}

// claim fills in the squares of the blocks a squeezed step is paid with: those
// the mover stands on, and those it newly takes, with the squares of the blocks
// it came from when it owes for them.
func (p *pace) claim(tr *tread, from [blocksPerSpace]uint8, owes bool) {
	for i := range blocksPerSpace {
		if tr.footing.used&(1<<i) == 0 {
			continue
		}
		b := tr.after.block(i)
		for _, sq := range b.Squares() {
			tr.under = appendNew(tr.under, sq)
		}
		p.gain(tr, b)
		for j := range blocksPerSpace {
			if owes && from[i]&(1<<j) != 0 {
				p.gain(tr, tr.before.block(j))
			}
		}
	}
}

// gain adds to what the step newly takes the squares of the block the mover had
// not stood on.
func (p *pace) gain(tr *tread, b Space) {
	for _, sq := range b.Squares() {
		if !p.stood(tr.before, sq) {
			tr.gains = appendNew(tr.gains, sq)
		}
	}
}

// usable says whether a squeezed step may use the block: none of its squares
// is solid, and the mover can pass whoever is there, or end with them on the
// last step.
func (p *pace) usable(b Space, last bool) bool {
	if last {
		return p.t.blockIn(b, p.occ, p.m, true) == StopNone
	}
	return p.t.clear(b) && !slices.ContainsFunc(b.Squares(), func(sq Square) bool {
		o, ok := occupantAt(p.occ, sq)
		return ok && !p.excused(sq) && !p.m.passes(o)
	})
}

// from is the blocks the mover can be in from which the block is one square
// away at most, on each axis, without slipping between two squares that both
// close a corner; a bit for each.
func (p *pace) from(before, b Space) (set uint8) {
	for i := range blocksPerSpace {
		if !p.has(i) {
			continue
		}
		a := before.block(i)
		dc, dr := b.At.Col-a.At.Col, b.At.Row-a.At.Row
		if max(dc, -dc, dr, -dr) <= 1 && !p.t.slips(a, dc, dr) {
			set |= 1 << i
		}
	}
	return set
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

// burden ranks what using the block costs: a door to open counts over 5 ft
// more for difficult terrain or a creature.
func (p *pace) burden(before, b Space) int {
	var door, dear int
	for _, sq := range b.Squares() {
		if p.stood(before, sq) {
			continue
		}
		if p.t.door(sq) == DoorClosed {
			door = 2
		}
		if _, held := occupantAt(p.occ, sq); held || p.t.DifficultFor(sq, p.m) {
			dear = 1
		}
	}
	return door + dear
}

// treadExtraDFt is what a step costs on top of the line: extraDFt for the
// squares it gains, and 5 ft more when squeezed (SRD 5.1: the extras add up).
func (t Terrain) treadExtraDFt(tr *tread, m Mover) int {
	extra := t.extraDFt(tr.gains, tr.occupied, m)
	if tr.footing.squeezed {
		extra += DFtPerSquare
	}
	return extra
}

// opened appends to the list the closed doors among the squares a step newly
// takes.
func (t Terrain) opened(list []Square, gains []Square) []Square {
	for _, sq := range gains {
		if t.door(sq) == DoorClosed {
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

// endBlock says why the mover cannot end its move with the space, or StopNone
// and whether it ends squeezed: the whole space must be free, a closed door
// aside, or, when the mover stands squeezed, one of its blocks. The squares it
// started on count as any other.
func (t Terrain) endBlock(s Space, f footing, occ Occupants, m Mover) (squeezed bool, by StopReason) {
	by = t.blockIn(s, occ, m, true)
	if by == StopNone || !f.squeezed {
		return false, by
	}
	for i := range blocksPerSpace {
		if f.has(i) && t.blockIn(s.block(i), occ, m, true) == StopNone {
			return true, StopNone
		}
	}
	return false, by
}

// SqueezedAt says whether a mover whose move ended with its stored square on at
// is squeezed there: it squeezes, its whole space is not free and a block of it
// is. It is Move.Squeezed for where a MoveUntil ended.
func (t Terrain) SqueezedAt(at Square, occ Occupants, m Mover) bool {
	if !m.maySqueeze() {
		return false
	}
	squeezed, _ := t.endBlock(m.space(at), anyBlock, occ, m)
	return squeezed
}

// mostSurface is the surface most of the squares a bigger mover stands on
// after a step have, as of reads each: the floor wins a tie, and water wins
// over climb. A one-square mover has its square's.
func mostSurface(tr *tread, of func(Square) Surface) Surface {
	n := tr.after.side()
	if n == 1 {
		return of(tr.after.At)
	}
	count := n * n
	if tr.under != nil {
		count = len(tr.under)
	}
	var floor int
	var other surfaceCount
	for i := range count {
		var sq Square
		if tr.under != nil {
			sq = tr.under[i]
		} else {
			sq = Square{tr.after.At.Col + i%n, tr.after.At.Row + i/n}
		}
		sf := of(sq)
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
