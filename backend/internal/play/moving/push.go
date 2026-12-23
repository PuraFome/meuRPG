package moving

import (
	"math"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// PushPlan is where a push would end.
type PushPlan struct {
	To grid.Square
	// Short says something stopped it before the whole push.
	Short bool
}

// PlanPush works out the push of a creature standing on from, away from source, by feet: the
// squares of the straight line (Euclidean, 5 ft a square) whose distance from the start is
// within the feet, up to the first one the creature cannot enter. occ holds the other
// creatures; any of them is in the way, whatever its size or side.
func PlanPush(t grid.Terrain, occ grid.OccupantMap, mover grid.Mover, source, from grid.Square, feet int) PushPlan {
	plan := PushPlan{To: from}
	line := pushLine(source, from, feet)
	for i, step := range line {
		if grid.LengthDFt(from, step.Square) > feet*10 {
			break
		}
		mv := t.Move(plan.To, step.Square, occ, mover)
		if mv.Blocked || len(mv.Opens) > 0 {
			plan.Short = true
			return plan
		}
		plan.To = step.Square
		if i == len(line)-1 {
			return plan
		}
	}
	return plan
}

// pushLine is the straight line from the target's square outwards, away from the source,
// as far as the whole squares of the push reach.
func pushLine(source, from grid.Square, feet int) []grid.Step {
	dc, dr := from.Col-source.Col, from.Row-source.Row
	norm := math.Hypot(float64(dc), float64(dr))
	if norm == 0 {
		return nil
	}
	n := float64(feet / grid.FeetPerSquare)
	end := grid.Square{Col: from.Col + int(math.Round(float64(dc)/norm*n)), Row: from.Row + int(math.Round(float64(dr)/norm*n))}
	return grid.Line(from, end)
}
