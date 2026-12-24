package zonemove

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The move of an area on a map. An area that asks who is near it (Flaming Sphere) rolls in a straight line to the square
// picked, stops before a wall and runs into the creature whose space holds that square; any other area is put on the square.
// The picked square is refused by the map the caller knows alone (Free); where the area stops is worked out on the map
// the move or the preview runs on: the real walls, or the ones the caller knows.

// Area is the area of a zone as a move reads it: its spell's definition and the size it was cast with.
type Area struct {
	Def    zonedef.Def
	SizeFt int
}

// Stander is a creature standing on the map. Seen says the eyes that move the area see it: the area stops on no square of
// its space. Shown says the caller sees it: it may be named to them.
type Stander struct {
	ID string
	// At is the space the creature takes, a rider's its mount's.
	At          grid.Space
	Seen, Shown bool
}

// Roll is where a move leaves the area and whom it runs into, the ones the caller sees first.
type Roll struct {
	Stop   grid.Square
	ByWall bool
	Rammed []string
}

// Squares are the squares the row of the zone keeps with its origin on the square: the near ones for an area that asks
// who is near it, else the ones it covers.
func (a Area) Squares(t grid.Terrain, origin grid.Square) []grid.Square {
	if a.Def.NearFt > 0 {
		return a.Def.NearSquares(t, origin)
	}
	shape := grid.Area{Shape: a.Def.Shape, SizeFt: a.SizeFt}
	return t.OpenArea(origin, shape.FromPoint(origin), a.Def.Corners)
}

// Free says the square may be picked: it is on the map the caller is shown and no wall of it.
func (a Area) Free(shown grid.Terrain, to grid.Square) bool {
	return shown.Grid.Contains(to) && !shown.Walls.Has(to)
}

// Roll moves the area from its square to the one picked. A free move (the master's of the card) goes through walls,
// and stops in none. An area that is not a sphere is put on the square (put).
func (a Area) Roll(t grid.Terrain, from, to grid.Square, standers []Stander, free bool) Roll {
	if a.Def.NearFt == 0 {
		return Roll{Stop: put(t, from, to, free)}
	}
	stops := t.BlocksEffect
	if free {
		stops = func(grid.Square) bool { return false }
	}
	path, byWall := line(from, to, stops)
	out := Roll{Stop: from, ByWall: byWall}
	for _, sq := range slices.Backward(path) {
		held := t.BlocksEffect(sq) || slices.ContainsFunc(standers, func(s Stander) bool { return s.Seen && s.At.Has(sq) })
		if !held {
			out.Stop = sq
			break
		}
	}
	if !byWall {
		out.Rammed = on(standers, to)
	}
	return out
}

// put is where an area that does not roll lands: the picked square, past any wall the line crosses; when nothing can be
// on that square, the last one of the line before it that nothing blocks, else the one it is on.
func put(t grid.Terrain, from, to grid.Square, free bool) grid.Square {
	if free || !t.BlocksEffect(to) {
		return to
	}
	for _, step := range slices.Backward(grid.Line(from, to)) {
		if !t.BlocksEffect(step.Square) {
			return step.Square
		}
	}
	return from
}

// line are the squares of the straight line between the two up to the first wall, and whether one cut it. A corner
// between two walls lets nothing through.
func line(from, to grid.Square, wall func(grid.Square) bool) (path []grid.Square, cut bool) {
	for _, step := range grid.Line(from, to) {
		if wall(step.Square) || step.Corner && wall(step.SideA) && wall(step.SideB) {
			return path, true
		}
		path = append(path, step.Square)
	}
	return path, false
}

// on are the creatures that hold the square, each once, the shown ones first.
func on(standers []Stander, sq grid.Square) []string {
	var shown, other []string
	for _, s := range standers {
		switch {
		case !s.At.Has(sq):
		case s.Shown:
			shown = append(shown, s.ID)
		default:
			other = append(other, s.ID)
		}
	}
	return append(shown, other...)
}

// Preview is what the caller is told of a move: t is the map as they know it, and rangeFt 0 a move with no distance
// (the master's of the card), which no wall stops.
func (a Area) Preview(t grid.Terrain, from, to grid.Square, standers []Stander, rangeFt int) *playv1.PreviewSpellZoneMoveResponse {
	roll := a.Roll(t, from, to, standers, rangeFt == 0)
	out := &playv1.PreviewSpellZoneMoveResponse{
		Origin: square(roll.Stop), DistanceFt: conv.Int32(grid.RangeFt(from, to)), StoppedByWall: roll.ByWall,
	}
	if rangeFt > 0 {
		out.MissingFt = conv.Int32(PastRange(rangeFt, from, to))
	}
	covered := a.Squares(t, roll.Stop)
	if a.Def.NearFt > 0 {
		out.NearSquares, covered = squares(covered), []grid.Square{roll.Stop}
	}
	out.Squares = squares(covered)
	shown := func(id string) bool {
		return slices.ContainsFunc(standers, func(s Stander) bool { return s.ID == id && s.Shown })
	}
	if len(roll.Rammed) > 0 && shown(roll.Rammed[0]) {
		out.RammedId = roll.Rammed[0]
	}
	return out
}

func square(s grid.Square) *playv1.SpellOrigin {
	return &playv1.SpellOrigin{Col: conv.Int32(s.Col), Row: conv.Int32(s.Row)}
}

func squares(sq []grid.Square) []*playv1.SpellOrigin {
	out := make([]*playv1.SpellOrigin, len(sq))
	for i, s := range sq {
		out[i] = square(s)
	}
	return out
}
