package mount

import (
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// LandingSquares are the squares a rider may get off onto: the neighbors of the mount that hold a creature of no kind, that a
// creature can stand on and that the rider can step to.
func LandingSquares(t grid.Terrain, mount grid.Square, occ grid.OccupantMap, rider grid.Mover) []grid.Square {
	var out []grid.Square
	for dc := -1; dc <= 1; dc++ {
		for dr := -1; dr <= 1; dr++ {
			sq := grid.Square{Col: mount.Col + dc, Row: mount.Row + dr}
			if sq == mount || !t.Standable(sq) {
				continue
			}
			if _, taken := occ.At(sq); taken || t.Move(mount, sq, occ, rider).Blocked {
				continue
			}
			out = append(out, sq)
		}
	}
	return out
}
