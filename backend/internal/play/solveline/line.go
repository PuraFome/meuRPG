// Package solveline is the line the players read once a puzzle is solved.
package solveline

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Of is what the players read once the puzzle is solved: the master's own
// text, or a generic line for what the action did, and nothing when it did nothing.
func Of(master string, outcome playv1.PuzzleSolveOutcome, pointName string) string {
	if master != "" {
		return master
	}
	switch outcome {
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_DOOR_OPENED:
		return "Uma porta se abriu."
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_POINT_REVEALED:
		if pointName == "" { // the players do not see the point: its name is not theirs to read
			return "Algo apareceu no mapa."
		}
		return pointName + " apareceu no mapa."
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_CLUE_REVEALED:
		return "Você ganhou uma pista." // the clue itself goes to the solver only
	}
	return ""
}
