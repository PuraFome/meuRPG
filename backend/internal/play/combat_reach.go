package play

import (
	"context"
	"math"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// How far an attack or a spell reaches on the grid.

// meleeReachFt is the reach of a melee attack that says none: 5 ft, the reach of a Touch spell.
const meleeReachFt = reach.TouchFt

// reachFt is how far an attack reaches: its range, its long range, or 5 ft for a melee attack that says none (reach.Attack).
func reachFt(rangeFt, longRangeFt int32) int32 {
	return reach.Attack(link.Attack{RangeFt: int(rangeFt), LongRangeFt: int(longRangeFt)}, false)
}

// holdReachFt is how far who's grapple and shove reach, in feet (SRD 5.1, "Grappling"): the one function the refusal, the
// master's warning, the target list and the end of a hold ask.
func (s *Service) holdReachFt(context.Context, pgx.Tx, string, playdb.Combatant) (int, error) {
	return combat.MeleeReachFt, nil
}

// distanceFt is the distance between two combatants on the grid for an attack's
// reach or a spell's range: the squares between the centers, rounded down, times
// 5 ft (RN-21, grid.RangeFt), so a diagonal neighbor is 5 ft away; false when
// either has no square.
func distanceFt(a, b playdb.Combatant) (int32, bool) {
	if !placed(a) || !placed(b) {
		return 0, false
	}
	return clamp32(grid.RangeFt(squareOfCombatant(a), squareOfCombatant(b)), 0, math.MaxInt32), true
}
