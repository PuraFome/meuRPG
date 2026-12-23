// Package words are the words the rows and events keep for some of the API's enums, read both ways.
package words

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The stored names of the "Ao resolver" actions (puzzles.solve_action).
const (
	SolveNotify      = "notify"
	SolveOpenDoor    = "open_door"
	SolveRevealPoint = "reveal_point"
	SolveRevealClue  = "reveal_clue"
)

// The words of featureUseEvent.Economy.
const (
	EconomyWordAction = "action"
	EconomyWordBonus  = "bonus_action"
	EconomyWordReact  = "reaction"
	EconomyWordNone   = "none"
)

// The two sides of a combat (combatants_side_valid).
const (
	SidePartyKey = "party"
	SideEnemyKey = "enemy"
)

func SolveActionOf(stored string) playv1.PuzzleSolveAction {
	switch stored {
	case SolveOpenDoor:
		return playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_OPEN_DOOR
	case SolveRevealPoint:
		return playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_POINT
	case SolveRevealClue:
		return playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_CLUE
	}
	return playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_NOTIFY
}

func SolveActionName(a playv1.PuzzleSolveAction) string {
	switch a {
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_OPEN_DOOR:
		return SolveOpenDoor
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_POINT:
		return SolveRevealPoint
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_CLUE:
		return SolveRevealClue
	}
	return SolveNotify
}

// The stored names of what "Ao resolver" did (puzzle_runs.solve_outcome).
var OutcomeNames = map[playv1.PuzzleSolveOutcome]string{
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_NOTIFIED:               "notified",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_DOOR_OPENED:            "door_opened",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_DOOR_NOT_CLOSED:        "door_not_closed",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_POINT_REVEALED:         "point_revealed",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_POINT_ALREADY_REVEALED: "point_already_revealed",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_CLUE_REVEALED:          "clue_revealed",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_CLUE_ALREADY_HAD:       "clue_already_had",
	playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_TARGET_GONE:            "target_gone",
}

func OutcomeName(o playv1.PuzzleSolveOutcome) string { return OutcomeNames[o] }

func OutcomeOf(stored string) playv1.PuzzleSolveOutcome {
	for o, name := range OutcomeNames {
		if name == stored {
			return o
		}
	}
	return playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_UNSPECIFIED
}

// EconomyWordOf is the word the event keeps for the economy a feature spends: the free and the movement cost none.
func EconomyWordOf(e rulesv1.ActionEconomy) string {
	switch e {
	case rulesv1.ActionEconomy_ACTION_ECONOMY_BONUS_ACTION:
		return EconomyWordBonus
	case rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION:
		return EconomyWordReact
	case rulesv1.ActionEconomy_ACTION_ECONOMY_FREE, rulesv1.ActionEconomy_ACTION_ECONOMY_MOVEMENT:
		return EconomyWordNone
	}
	return EconomyWordAction
}

// EconomyOfWord is the line's economy of the word the event keeps, UNSPECIFIED for an event that kept none.
func EconomyOfWord(w string) playv1.FeatureEconomy {
	switch w {
	case EconomyWordAction:
		return playv1.FeatureEconomy_FEATURE_ECONOMY_ACTION
	case EconomyWordBonus:
		return playv1.FeatureEconomy_FEATURE_ECONOMY_BONUS_ACTION
	case EconomyWordReact:
		return playv1.FeatureEconomy_FEATURE_ECONOMY_REACTION
	case EconomyWordNone:
		return playv1.FeatureEconomy_FEATURE_ECONOMY_NONE
	}
	return playv1.FeatureEconomy_FEATURE_ECONOMY_UNSPECIFIED
}

// CoverMarkKey is a cover as the table stores the master's mark, and false for
// UNSPECIFIED (not a cover).
func CoverMarkKey(c playv1.CoverDegree) (string, bool) {
	switch c {
	case playv1.CoverDegree_COVER_DEGREE_NONE:
		return "none", true
	case playv1.CoverDegree_COVER_DEGREE_HALF:
		return "half", true
	case playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS:
		return "three_quarters", true
	case playv1.CoverDegree_COVER_DEGREE_TOTAL:
		return "total", true
	}
	return "", false
}

// SideKeyOf is the side as the table stores it, and false for UNSPECIFIED (not a side).
func SideKeyOf(side playv1.CombatantSide) (string, bool) {
	switch side {
	case playv1.CombatantSide_COMBATANT_SIDE_PARTY:
		return SidePartyKey, true
	case playv1.CombatantSide_COMBATANT_SIDE_ENEMY:
		return SideEnemyKey, true
	}
	return "", false
}

// SideProto is a combatant's side as the API says it.
func SideProto(side string) playv1.CombatantSide {
	if side == SidePartyKey {
		return playv1.CombatantSide_COMBATANT_SIDE_PARTY
	}
	return playv1.CombatantSide_COMBATANT_SIDE_ENEMY
}
