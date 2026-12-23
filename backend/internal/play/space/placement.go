// Package space holds the rules of where a creature goes on the grid, over plain values.
package space

import (
	"math"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// keepApartSquares is how close to a player's character a creature is not placed
// on its own: 10 ft, two squares by the distance of an attack (RN-21), so it never
// starts within the reach of one.
const keepApartSquares = 2

// halves splits a side of the grid in two: the middle of the map.
const halves = 2

// Body is a creature that already stands on the map.
type Body struct {
	At grid.Square
	// Party says it is a player's character.
	Party bool
}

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

// NewPlacement works out the squares in play: who stands where, and the middle of
// the fight, center when it is a square of the grid, else the middle of the grid.
func NewPlacement(terrain grid.Terrain, bodies []Body, center *grid.Square) *Placement {
	p := &Placement{terrain: terrain, taken: map[grid.Square]bool{}}
	for _, b := range bodies {
		p.taken[b.At] = true
		if b.Party {
			p.party = append(p.party, b.At)
		}
	}
	p.center = grid.Square{Col: terrain.Grid.Columns / halves, Row: terrain.Grid.Rows / halves}
	if center != nil && terrain.Grid.Contains(*center) {
		p.center = *center
	}
	return p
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

// Next picks the square for one more creature and takes it, or reports that the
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
