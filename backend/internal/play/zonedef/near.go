package zonedef

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// An area that asks who is near it (Flaming Sphere) covers its square of origin alone, and its row keeps the squares
// near it: that square and the ones around it that no wall cuts off, as the walls stood when the area was put there.

// NearOf is how far from the area of the spell's zone a creature is near it, 0 for a spell with no such zone.
func NearOf(sp link.Spell) int {
	d, _ := OfSpell(sp)
	return d.NearFt
}

// NearSquares are the squares near the area with its origin on the square: nil for an area that asks only who is in it,
// and for an origin inside a wall or off the map.
func (d Def) NearSquares(t grid.Terrain, origin grid.Square) []grid.Square {
	if d.NearFt == 0 {
		return nil
	}
	n := d.NearFt / grid.FeetPerSquare
	var around []grid.Square
	for row := origin.Row - n; row <= origin.Row+n; row++ {
		for col := origin.Col - n; col <= origin.Col+n; col++ {
			around = append(around, grid.Square{Col: col, Row: row})
		}
	}
	return t.OpenArea(origin, around, false)
}

// Covered reads the squares a zone row keeps: the ones the area covers and, for an area that asks who is near it, the
// set of the near ones.
func (d Def) Covered(origin grid.Square, kept []grid.Square) (covered []grid.Square, near map[grid.Square]bool) {
	if d.NearFt == 0 || len(kept) == 0 {
		return kept, nil
	}
	near = make(map[grid.Square]bool, len(kept))
	for _, sq := range kept {
		near[sq] = true
	}
	return []grid.Square{origin}, near
}
