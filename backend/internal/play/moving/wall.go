package moving

import (
	"errors"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The largest a wall is, in feet: a straight wall's length and a ring's diameter.
const (
	WallLineFt = 60
	wallRingFt = 20
)

// wallReachFt is how far from the damaging side the wall hurts.
const wallReachFt = 10

// Wall is a wall as the caster laid it.
type Wall struct {
	// Ring says the wall is a ring around the point of origin; otherwise it is a straight wall from it.
	Ring bool `json:"ring,omitempty"`
	// Dir is the way a straight wall runs from the point of origin; unset for a ring.
	Dir grid.Direction `json:"dir"`
	// LengthFt is the straight wall's length or the ring's diameter, never 0.
	LengthFt int `json:"length_ft"`
	// Side is the side that deals the damage: left or right of a straight wall, inner or outer of a ring.
	Side playv1.WallSide `json:"side"`
}

// WallSideNames are the names the zone row keeps for the sides (WallOfRow reads them back).
var WallSideNames = map[playv1.WallSide]string{
	playv1.WallSide_WALL_SIDE_LEFT:  "left",
	playv1.WallSide_WALL_SIDE_RIGHT: "right",
	playv1.WallSide_WALL_SIDE_INNER: "inner",
	playv1.WallSide_WALL_SIDE_OUTER: "outer",
}

// ReadWall checks a wall the request sends and fills in its full size.
// A straight wall runs in one of the eight directions and has a left or a right side.
// A ring has no direction and an inner or an outer side.
func ReadWall(w *playv1.SpellWall) (Wall, error) {
	side := w.GetSide()
	spec := Wall{Ring: w.GetRing(), Side: side}
	size, sideOK := WallLineFt, side == playv1.WallSide_WALL_SIDE_LEFT || side == playv1.WallSide_WALL_SIDE_RIGHT
	if w.GetRing() {
		size, sideOK = wallRingFt, side == playv1.WallSide_WALL_SIDE_INNER || side == playv1.WallSide_WALL_SIDE_OUTER
		if w.GetDirection() != nil {
			return Wall{}, errors.New("a ringed wall has no direction")
		}
	} else {
		if w.GetDirection() == nil {
			return Wall{}, errors.New("a straight wall needs its direction")
		}
		spec.Dir = grid.Direction{Dx: int(w.GetDirection().GetDx()), Dy: int(w.GetDirection().GetDy())}
		if !spec.Dir.Valid() {
			return Wall{}, errors.New("the direction must be one of the eight: dx and dy from -1 to 1, not both 0")
		}
	}
	if !sideOK {
		return Wall{}, errors.New("the side must be LEFT or RIGHT for a straight wall and INNER or OUTER for a ring")
	}
	length, err := wallLength(int(w.GetLengthFt()), size)
	spec.LengthFt = length
	return spec, err
}

// wallLength is the length a request asks for: 0 is the full size, anything else a multiple of 5 up to the size.
func wallLength(asked, size int) (int, error) {
	if asked == 0 {
		return size, nil
	}
	if asked < grid.FeetPerSquare || asked > size || asked%grid.FeetPerSquare != 0 {
		return 0, errors.New("length_ft must be a multiple of 5 up to the spell's size (60 for a straight wall, 20 for a ring), or 0 for the full size")
	}
	return asked, nil
}

// WallOfRow rebuilds the wall a zone row keeps; nil for a zone that is no wall.
func WallOfRow(side string, dx, dy int16, lengthFt int32) *Wall {
	w := &Wall{Dir: grid.Direction{Dx: int(dx), Dy: int(dy)}, LengthFt: int(lengthFt)}
	switch side {
	case "left":
		w.Side = playv1.WallSide_WALL_SIDE_LEFT
	case "right":
		w.Side = playv1.WallSide_WALL_SIDE_RIGHT
	case "inner":
		w.Side, w.Ring = playv1.WallSide_WALL_SIDE_INNER, true
	case "outer":
		w.Side, w.Ring = playv1.WallSide_WALL_SIDE_OUTER, true
	default:
		return nil
	}
	return w
}

// RingFt is the distance of the squares of a ring from the point of origin, in feet.
// It is the radius taken up to the next multiple of 5.
func (w Wall) RingFt() int {
	return (w.LengthFt/2 + grid.FeetPerSquare - 1) / grid.FeetPerSquare * grid.FeetPerSquare
}

// Shape is the shape and the size the zone view tells: a line of the wall's length, or a sphere of the ring's radius.
func (w Wall) Shape() (grid.Shape, int) {
	if w.Ring {
		return grid.ShapeSphere, w.RingFt()
	}
	return grid.ShapeLine, w.LengthFt
}

// squares are the squares of the wall laid from the point of origin, before the terrain is looked at.
//
// A straight wall starts on the point of origin.
// It takes one square at a time in its direction.
// A square is in while its distance from the point of origin, plus the square itself, is at most the length.
// The distance is the map's own, so a wall of 60 feet has 12 squares along a row and 9 along a diagonal.
//
// A ring is the squares at the radius from the point of origin.
// The radius is half the diameter, taken up to the next multiple of 5.
// A diameter of 20 feet is the squares 10 feet out.
// A diameter of 10 feet is the 8 squares around the point of origin.
func (w Wall) Squares(origin grid.Square) []grid.Square {
	if w.Ring {
		return w.ringSquares(origin)
	}
	var out []grid.Square
	if !w.Dir.Valid() {
		return out
	}
	for k := 0; k <= w.LengthFt/grid.FeetPerSquare; k++ {
		sq := grid.Square{Col: origin.Col + k*w.Dir.Dx, Row: origin.Row + k*w.Dir.Dy}
		if grid.RangeFt(origin, sq)+grid.FeetPerSquare > w.LengthFt {
			break
		}
		out = append(out, sq)
	}
	return out
}

func (w Wall) ringSquares(origin grid.Square) []grid.Square {
	out := []grid.Square{}
	reach := w.RingFt() / grid.FeetPerSquare
	for dr := -reach; dr <= reach; dr++ {
		for dc := -reach; dc <= reach; dc++ {
			sq := grid.Square{Col: origin.Col + dc, Row: origin.Row + dr}
			if d := grid.RangeFt(origin, sq); d <= w.RingFt() && d > w.RingFt()-grid.FeetPerSquare {
				out = append(out, sq)
			}
		}
	}
	return out
}

// Laid is the squares of the wall on the map: the ones off the map and the walls of the map are left out and, in a
// straight wall, the first of them ends it. The ring is cut like any area, by the line of effect from its center.
func (w Wall) Laid(t grid.Terrain, origin grid.Square) []grid.Square {
	raw := w.Squares(origin)
	open := t.OpenArea(origin, raw, false)
	if w.Ring {
		return open
	}
	for i, sq := range raw {
		if !slices.Contains(open, sq) {
			return raw[:i]
		}
	}
	return raw
}

// Reach is the squares of the wall and the squares within 10 feet of it that lie on the damaging side.
//
// Of a straight wall the side is the sign of a cross product.
// It is the direction of the wall crossed with the way from the point of origin to the square.
// Rows grow downward on the map, so a wall that runs east (dx 1, dy 0) has its left to the north.
// The squares of the row above it have a negative cross product, which is LEFT.
// The squares below it have a positive one, which is RIGHT.
// A square level with the wall, beyond its ends, is on neither side.
//
// Of a ring, INNER is the squares closer to the point of origin than the ring.
// OUTER is the squares farther.
func (w Wall) Reach(origin grid.Square, wall []grid.Square) map[grid.Square]bool {
	out := make(map[grid.Square]bool, len(wall)*3)
	span := wallReachFt / grid.FeetPerSquare
	for _, sq := range wall {
		out[sq] = true
		for dr := -span; dr <= span; dr++ {
			for dc := -span; dc <= span; dc++ {
				near := grid.Square{Col: sq.Col + dc, Row: sq.Row + dr}
				if grid.RangeFt(sq, near) <= wallReachFt && w.onDamagingSide(origin, near) {
					out[near] = true
				}
			}
		}
	}
	return out
}

// onDamagingSide says whether the square lies on the side of the wall that deals damage.
func (w Wall) onDamagingSide(origin, sq grid.Square) bool {
	if w.Ring {
		inside := grid.RangeFt(origin, sq) < w.RingFt()
		return inside == (w.Side == playv1.WallSide_WALL_SIDE_INNER)
	}
	cross := w.Dir.Dx*(sq.Row-origin.Row) - w.Dir.Dy*(sq.Col-origin.Col)
	if w.Side == playv1.WallSide_WALL_SIDE_LEFT {
		return cross < 0
	}
	return cross > 0
}

// Burning is the squares of the damaging side that are not the wall's own, for a wall laid as these squares from the origin.
func (w Wall) Burning(origin grid.Square, wall []grid.Square) []grid.Square {
	own := make(map[grid.Square]bool, len(wall))
	for _, sq := range wall {
		own[sq] = true
	}
	var out []grid.Square
	for sq := range w.Reach(origin, wall) {
		if !own[sq] {
			out = append(out, sq)
		}
	}
	slices.SortFunc(out, func(a, b grid.Square) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Col - b.Col
	})
	return out
}
