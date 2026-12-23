package combat

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// RoutineAttackKey marks an action that a step of a Multiattack with no attack roll took first (a Frightful Presence): the
// routine's attacks are all still to make. Like ContestAttackKey it is no attack of the sheet.
const RoutineAttackKey = "special:multiattack"

// RoutineOpen says a step of a Multiattack can still be part of the turn's action: it is free, or the routine is what
// took it (its attacks or one of its other steps).
func RoutineOpen(turn TurnState) bool {
	return !turn.ActionUsed || turn.AttacksMade > 0 || turn.LastAttackKey == RoutineAttackKey
}

// StepsAllowed is how many times a turn's Multiattack of the creature takes the stat block action as a step: the step's
// Count, once for one with no number, the most of any of the routines; 0 when no routine names it.
func StepsAllowed(plan *rules.MonsterPlan, actionKey string) int {
	allowed := 0
	for _, a := range plan.Actions {
		for _, step := range slices.Concat(a.Routines...) {
			if step.ActionKey != "" && step.ActionKey == actionKey {
				allowed = max(allowed, step.Count, 1)
			}
		}
	}
	return allowed
}
