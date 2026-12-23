package space

import (
	"math"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Pushed is where a push would end. Short says something stopped it before its whole distance.
type Pushed struct {
	To    grid.Square
	Short bool
}

// Push works out the push of a creature whose stored square is from, straight away from the source along the gap
// between the two spaces (Mover.Side is the side of the pushed one), by feet: the squares of the straight line
// (Euclidean, 5 ft a square) whose distance from the start is within the feet, up to the first one where its whole
// space cannot go. occ holds the other creatures; any of them is in the way, whatever its size or side.
func Push(t grid.Terrain, occ grid.OccupantMap, mover grid.Mover, source grid.Space, from grid.Square, feet int) Pushed {
	plan := Pushed{To: from}
	dc, dr := grid.Gap(source, grid.Space{At: from, Side: mover.Side})
	for _, step := range pushLine(dc, dr, from, feet) {
		if grid.LengthDFt(from, step.Square) > feet*10 {
			break
		}
		mv := t.Move(plan.To, step.Square, occ, mover)
		if mv.Blocked || len(mv.Opens) > 0 {
			plan.Short = true
			return plan
		}
		plan.To = step.Square
	}
	return plan
}

// pushLine is the straight line from the pushed creature's square outwards, in the direction (dc, dr), as far as the
// whole squares of the push reach.
func pushLine(dc, dr int, from grid.Square, feet int) []grid.Step {
	norm := math.Hypot(float64(dc), float64(dr))
	if norm == 0 {
		return nil
	}
	n := float64(feet / grid.FeetPerSquare)
	end := grid.Square{Col: from.Col + int(math.Round(float64(dc)/norm*n)), Row: from.Row + int(math.Round(float64(dr)/norm*n))}
	return grid.Line(from, end)
}
