package moving

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// MarkTrapOnRoute names on a reachable square the first known trap the straight move there
// runs into; a jump runs into a trap only where it lands.
func MarkTrapOnRoute(r *playv1.ReachableSquare, ahead []maplink.Trap, from grid.Square, jump bool) {
	to := grid.Square{Col: int(r.GetCol()), Row: int(r.GetRow())}
	steps := grid.Line(from, to)
	if jump {
		steps = steps[len(steps)-1:] // a jump fires a trap only where it lands
	}
	for _, step := range steps {
		if i := slices.IndexFunc(ahead, func(t maplink.Trap) bool { return t.Covers(step.Square) }); i >= 0 {
			r.KnownTrapPointId, r.KnownTrapName = ahead[i].PointID, ahead[i].Name
			return
		}
	}
}

// TrapsAhead are the traps that fire on entering an area the mover is not standing in.
func TrapsAhead(known []maplink.Trap, from grid.Square) []maplink.Trap {
	var ahead []maplink.Trap
	for _, t := range known {
		if t.OnEnter && len(t.Squares) > 0 && !t.Covers(from) {
			ahead = append(ahead, t)
		}
	}
	return ahead
}
