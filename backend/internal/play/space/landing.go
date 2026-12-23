package space

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Landing are the stored squares a rider may get off onto, next to the mount's whole space: the whole space of the
// rider stands there with nobody in it, and the rider can step to it from the nearest square of the mount.
func Landing(t grid.Terrain, mount grid.Space, occ grid.OccupantMap, rider grid.Mover) []grid.Square {
	side := rider.Size.Side()
	return slices.DeleteFunc(freeAround(t, mount, occ, side, 1), func(sq grid.Square) bool {
		from := mount.Nearest(sq)
		return t.Move(from, grid.Space{At: sq, Side: side}.Nearest(from), occ, rider).Blocked
	})
}

// LandingFar is where a rider with no square next to the mount ends: the free stored squares for its space within
// reach squares of the mount's.
func LandingFar(t grid.Terrain, mount grid.Space, occ grid.OccupantMap, rider grid.Mover, reach int) []grid.Square {
	return freeAround(t, mount, occ, rider.Size.Side(), reach)
}

// freeAround are the stored squares whose space of the side is within reach squares of the mount's, apart from it, can
// be stood on and has nobody: column by column.
func freeAround(t grid.Terrain, mount grid.Space, occ grid.OccupantMap, side, reach int) []grid.Square {
	var out []grid.Square
	end := max(mount.Side, 1) + reach
	for dc := 1 - side - reach; dc < end; dc++ {
		for dr := 1 - side - reach; dr < end; dr++ {
			s := grid.Space{At: grid.Square{Col: mount.At.Col + dc, Row: mount.At.Row + dr}, Side: side}
			if !s.Overlaps(mount) && !slices.ContainsFunc(s.Squares(), func(sq grid.Square) bool {
				_, taken := occ.At(sq)
				return taken || !t.Standable(sq)
			}) {
				out = append(out, s.At)
			}
		}
	}
	return out
}

// NearerLanding orders the landings of a rider of the size by the gap to the mount's space, then by row, then by column.
func NearerLanding(mount grid.Space, rider grid.Size) func(a, b grid.Square) int {
	gap := func(sq grid.Square) int {
		dc, dr := grid.Gap(mount, grid.SpaceOf(sq, rider))
		return dc*dc + dr*dr
	}
	return func(a, b grid.Square) int {
		switch {
		case gap(a) != gap(b):
			return gap(a) - gap(b)
		case a.Row != b.Row:
			return a.Row - b.Row
		}
		return a.Col - b.Col
	}
}
