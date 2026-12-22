package moving

import (
	"math"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// squareBehind is the square before the last one of the line from from to to: from itself for a line of one square.
func squareBehind(from, to grid.Square) grid.Square {
	if line := grid.Line(from, to); len(line) > 1 {
		return line[len(line)-2].Square
	}
	return from
}

// CanLeave says whether a long jump from from to to may leave the creature it drags on sq: a creature can stand there, and
// sq is the square behind the landing or a step from the landing reaches it.
func CanLeave(t grid.Terrain, from, to, sq grid.Square, mover grid.Mover) bool {
	return sq != to && t.Standable(sq) && (sq == squareBehind(from, to) || !t.Move(to, sq, grid.OccupantMap{}, mover).Blocked)
}

// JumpDragSquare is the square a creature dragged by a long jump from from to to ends on: the one behind the landing, else
// another one touching the landing, dry before water, then nearest to where the jump began, then in reading order. free says
// whether no creature holds a square, as far as the viewer knows. It reports false when there is none.
func JumpDragSquare(t grid.Terrain, from, to grid.Square, mover grid.Mover, free func(grid.Square) bool) (grid.Square, bool) {
	fits := func(sq grid.Square) bool { return CanLeave(t, from, to, sq, mover) && free(sq) }
	wet := func(sq grid.Square) bool { return t.Surface.Get(sq.Col, sq.Row) == grid.SurfaceWater }
	if behind := squareBehind(from, to); fits(behind) && !wet(behind) {
		return behind, true
	}
	var dry, water []grid.Square
	for dc := -1; dc <= 1; dc++ {
		for dr := -1; dr <= 1; dr++ {
			switch sq := (grid.Square{Col: to.Col + dc, Row: to.Row + dr}); {
			case !fits(sq):
			case wet(sq):
				water = append(water, sq)
			default:
				dry = append(dry, sq)
			}
		}
	}
	for _, found := range [][]grid.Square{dry, water} {
		if len(found) > 0 {
			return slices.MinFunc(found, NearerTo(from)), true
		}
	}
	return grid.Square{}, false
}

// SayDragged fills where the dragged creature ends for each square of a long jump's options, and refuses the squares that
// have no room for it.
func SayDragged(out *playv1.GetMoveOptionsResponse, t grid.Terrain, from grid.Square, mover grid.Mover, free func(grid.Square) bool) {
	reachable := out.Reachable[:0]
	for _, r := range out.Reachable {
		sq, ok := JumpDragSquare(t, from, grid.Square{Col: int(r.Col), Row: int(r.Row)}, mover, free)
		if !ok {
			out.Refused = append(out.Refused, &playv1.RefusedSquare{Col: r.Col, Row: r.Row, Reason: playv1.MoveRefusal_MOVE_REFUSAL_NO_ROOM_TO_DRAG})
			continue
		}
		r.DraggedTo = &playv1.DraggedSquare{Col: clamp32(sq.Col, 0, math.MaxInt32), Row: clamp32(sq.Row, 0, math.MaxInt32)}
		reachable = append(reachable, r)
	}
	out.Reachable = reachable
}
