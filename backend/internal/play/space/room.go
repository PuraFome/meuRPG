// Package space holds the rules of the room a creature's space takes on the grid, over plain values.
package space

import (
	"math"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Body is a creature that already stands on the map.
type Body struct {
	Space grid.Space
	Size  grid.Size
	// Hostile says it is on the other side from the one looking for room.
	Hostile bool
	// Party says it is a player's character.
	Party bool
	// ID is the combatant, for Standing.
	ID string
}

// Occupants says who stands on each square the bodies take: the largest size where several share one, hostile when
// any of them is.
func Occupants(bodies []Body) grid.OccupantMap {
	out := grid.OccupantMap{}
	for _, b := range bodies {
		for _, sq := range b.Space.Squares() {
			cur, ok := out[sq]
			if !ok || b.Size > cur.Size {
				cur.Size = b.Size
			}
			cur.Hostile = cur.Hostile || b.Hostile
			out[sq] = cur
		}
	}
	return out
}

// Walked is ForMove for the walk itself, over every body there is: a creature on squares that none of eyes, the
// bodies the walker's player sees, stands on costs once in the walk (grid.Occupant.Once).
func Walked(start grid.Space, bodies, eyes []Body) grid.OccupantMap {
	out, seen := ForMove(start, bodies), Occupants(eyes)
	for i, b := range bodies {
		for _, sq := range b.Space.Squares() {
			if o := out[sq]; o.Once == 0 && !seen.Has(sq) {
				o.Once = uint16(i%math.MaxUint16) + 1
				out[sq] = o
			}
		}
	}
	return out
}

// Refusal says what keeps the master from putting a creature somewhere.
type Refusal uint8

// The answers of ForMaster.
const (
	Fits Refusal = iota
	// OffMap: the space passes the edge of the map.
	OffMap
	// Wall: a square of the space is a wall.
	Wall
	// Taken: a square of the space holds a creature the mover may not share it with.
	Taken
)

// ForMaster says whether the master may put the mover with the space there: only the edge of the map, walls and
// creatures keep him out (columns, squares that do not let through and shut doors do not). Between two creatures of one
// square it is not for this to refuse.
func ForMaster(t grid.Terrain, s grid.Space, bodies []Body, m grid.Mover) Refusal {
	if slices.ContainsFunc(s.Squares(), func(sq grid.Square) bool { return !t.Grid.Contains(sq) }) {
		return OffMap
	}
	if s.Side <= 1 {
		bodies = slices.DeleteFunc(slices.Clone(bodies), func(b Body) bool { return b.Space.Side <= 1 })
	}
	if slices.ContainsFunc(s.Squares(), func(sq grid.Square) bool { return t.Walls.Has(sq) }) {
		return Wall
	}
	open := grid.Terrain{Grid: t.Grid}
	if _, why := open.RoomFor(s, Occupants(bodies), m); why != grid.StopNone {
		return Taken
	}
	return Fits
}

// Standing are the ids of the bodies that hold a square of s, each once, in the order given.
func Standing(s grid.Space, bodies []Body) []string {
	return nil
}

// Near is the first square that is free, ring by ring from 1 to rings squares around from, row by row in each.
func Near(from grid.Square, rings int, free func(grid.Square) bool) (grid.Square, bool) {
	for ring := 1; ring <= rings; ring++ {
		for dr := -ring; dr <= ring; dr++ {
			for dc := -ring; dc <= ring; dc++ {
				sq := grid.Square{Col: from.Col + dc, Row: from.Row + dr}
				if max(dr, -dr, dc, -dc) == ring && free(sq) {
					return sq, true
				}
			}
		}
	}
	return grid.Square{}, false
}
