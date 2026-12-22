package moving

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// mountSearchReach is how far, in squares, a rider with no free neighbor looks for the nearest free square.
const mountSearchReach = 10

// FreeSquaresAround are the squares within mountSearchReach of at that a creature can stand on and none holds.
func FreeSquaresAround(terrain grid.Terrain, occ grid.OccupantMap, at grid.Square) []grid.Square {
	var out []grid.Square
	for dc := -mountSearchReach; dc <= mountSearchReach; dc++ {
		for dr := -mountSearchReach; dr <= mountSearchReach; dr++ {
			sq := grid.Square{Col: at.Col + dc, Row: at.Row + dr}
			if _, taken := occ.At(sq); sq != at && !taken && terrain.Standable(sq) {
				out = append(out, sq)
			}
		}
	}
	return out
}

// NearerTo orders squares by their distance to at, then by row, then by column.
func NearerTo(at grid.Square) func(a, b grid.Square) int {
	dist := func(sq grid.Square) int { return (sq.Col-at.Col)*(sq.Col-at.Col) + (sq.Row-at.Row)*(sq.Row-at.Row) }
	return func(a, b grid.Square) int {
		switch {
		case dist(a) != dist(b):
			return dist(a) - dist(b)
		case a.Row != b.Row:
			return a.Row - b.Row
		}
		return a.Col - b.Col
	}
}
