package moving

import (
	"math"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// keepApartSquares is how close to a player's character a creature is not placed
// on its own: 10 ft, two squares by the distance of an attack (RN-21), so it never
// starts within the reach of one.
const keepApartSquares = 2

// halves splits a side of the grid in two: the middle of the map.
const halves = 2

// Placement picks the squares of the combatants that come to a map without one
// ("Colocar no mapa", the NPCs when the combat begins). A square is allowed when a
// creature can stand on it (no wall, no column, no shut door) and nobody is on it.
// Among the allowed squares, the ones farther than keepApartSquares from every
// player's character come first, and the one nearest the middle of the fight wins;
// when none is that far, the allowed square farthest from the players wins.
type Placement struct {
	terrain grid.Terrain
	taken   map[grid.Square]bool
	party   []grid.Square
	center  grid.Square
}

// apart is how many squares the square is from the nearest player's character,
// math.MaxInt when there is none.
func (p *Placement) apart(sq grid.Square) int {
	d := math.MaxInt
	for _, o := range p.party {
		d = min(d, grid.RangeSquares(o, sq))
	}
	return d
}

// spot is an allowed square and how it ranks.
type spot struct {
	sq    grid.Square
	apart int // squares from the nearest player's character
	away  int // squared distance from the middle of the fight
}

// far says the square is out of reach of every player's character.
func (c spot) far() bool { return c.apart > keepApartSquares }

// beats says whether c is the better square: a far one over one that is not, the
// nearer the middle among the far, and the farther from the players among the rest
// (the middle breaks a tie).
func (c spot) beats(o spot) bool {
	switch {
	case c.far() != o.far():
		return c.far()
	case !c.far() && c.apart != o.apart:
		return c.apart > o.apart
	}
	return c.away < o.away
}

// Next picks the square for one more combatant and takes it, or reports that the
// map has no square left that a creature can stand on. Squares are read row by
// row, so a tie goes to the first.
func (p *Placement) Next() (grid.Square, bool) {
	var best spot
	found := false
	for row := range p.terrain.Grid.Rows {
		for col := range p.terrain.Grid.Columns {
			sq := grid.Square{Col: col, Row: row}
			if p.taken[sq] || !p.terrain.Standable(sq) {
				continue
			}
			c := spot{sq: sq, apart: p.apart(sq), away: centerDistance(p.center, sq)}
			if !found || c.beats(best) {
				best, found = c, true
			}
		}
	}
	if found {
		p.taken[best.sq] = true
	}
	return best.sq, found
}

// centerDistance orders the squares by how close they are to the middle: the
// squared straight distance, exact in integers.
func centerDistance(a, b grid.Square) int {
	dc, dr := a.Col-b.Col, a.Row-b.Row
	return dc*dc + dr*dr
}

// NewPlacement works out the squares in play from who stands where (occupied), which of them are player's characters (party)
// and the middle of the fight: center when it is a square of the map, else the middle of the grid.
func NewPlacement(terrain grid.Terrain, occupied, party []grid.Square, center *grid.Square) *Placement {
	p := &Placement{terrain: terrain, taken: map[grid.Square]bool{}, party: party}
	for _, sq := range occupied {
		p.taken[sq] = true
	}
	p.center = grid.Square{Col: terrain.Grid.Columns / halves, Row: terrain.Grid.Rows / halves}
	if center != nil && terrain.Grid.Contains(*center) {
		p.center = *center
	}
	return p
}

// mountSearchReach is how far, in squares, a rider with no free neighbor looks for the nearest free square.
const mountSearchReach = 10

// ThrownSquare is the square a rider thrown off a mount that stands on at lands on: the nearest free neighbor of the mount,
// in the order of distance, then row, then column. With no free neighbor it is the nearest free square, and noRoom says so.
func ThrownSquare(t grid.Terrain, occ grid.OccupantMap, at grid.Square, mover grid.Mover) (to grid.Square, noRoom bool) {
	if near := LandingSquares(t, at, occ, mover); len(near) > 0 {
		return slices.MinFunc(near, grid.NearerTo(at)), false
	}
	if far := t.FreeSquaresAround(occ, at, mountSearchReach); len(far) > 0 {
		return slices.MinFunc(far, grid.NearerTo(at)), true
	}
	return at, true
}
