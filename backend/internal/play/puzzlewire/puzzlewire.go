// Package puzzlewire turns a puzzle of the rules into the messages of the API and back.
package puzzlewire

import (
	pkgv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaignpackage/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/campaignpackage"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// Ints are the numbers as ints.
func Ints(in []int32) []int {
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

// Symbols are the symbols of a puzzle as the API says them.
func Symbols(in []puzzle.Symbol) []*playv1.PuzzleSymbol {
	out := make([]*playv1.PuzzleSymbol, len(in))
	for i, s := range in {
		out[i] = &playv1.PuzzleSymbol{Key: s.Key, NamePt: s.NamePT}
	}
	return out
}

// LightsSize is the side of the grid of lights.
func LightsSize(cfg *playv1.PuzzleConfig) int { return int(cfg.GetLights().GetSize()) }

// LightsState is a lights puzzle's state.
func LightsState(n int, state uint64) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Lights{Lights: &playv1.LightsState{Lit: puzzle.LightsToBools(n, state)}}}
}

// RiddleState is a riddle's state.
func RiddleState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Riddle{Riddle: &playv1.RiddleState{}}}
}

// CipherState is a cipher's state.
func CipherState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Cipher{Cipher: &playv1.CipherState{}}}
}

// CipherKey is the rules package's view of a solution's key.
func CipherKey(sol *playv1.CipherSolution) puzzle.CipherKey {
	return puzzle.CipherKey{Shift: int(sol.GetShift()), Keyword: sol.GetKeyword()}
}

// StageSolveTarget checks the target of an action that has one and writes it, with
// the new ids, into out.
func StageSolveTarget(in *campaignpackage.Import, name string, on, out *playv1.PuzzleOnSolve) pkgv1.PackageProblemReason {
	kind := pkgv1.PackageProblemKind_PACKAGE_PROBLEM_KIND_PUZZLE
	switch out.GetAction() {
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_OPEN_DOOR:
		t := on.GetDoor()
		if t == nil || in.Facts.DoorAt == nil || !in.Facts.DoorAt(t.GetMapId(), int(t.GetCol()), int(t.GetRow())) {
			return pkgv1.PackageProblemReason_PACKAGE_PROBLEM_REASON_NOT_IN_PACKAGE
		}
		out.Target = &playv1.PuzzleOnSolve_Door{Door: &playv1.PuzzleDoorTarget{
			MapId: in.IDs.Ref("map", t.GetMapId(), kind, name), Col: t.GetCol(), Row: t.GetRow(),
		}}
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_POINT:
		t := on.GetPoint()
		if t == nil || in.Facts.PointMap[t.GetPointId()] != t.GetMapId() || in.Facts.PointKind[t.GetPointId()] == "light" {
			return pkgv1.PackageProblemReason_PACKAGE_PROBLEM_REASON_NOT_IN_PACKAGE
		}
		out.Target = &playv1.PuzzleOnSolve_Point{Point: &playv1.PuzzlePointTarget{
			MapId: in.IDs.Ref("map", t.GetMapId(), kind, name), PointId: in.IDs.Ref("point", t.GetPointId(), kind, name),
		}}
	case playv1.PuzzleSolveAction_PUZZLE_SOLVE_ACTION_REVEAL_CLUE:
		t := on.GetClue()
		if t == nil {
			return pkgv1.PackageProblemReason_PACKAGE_PROBLEM_REASON_INVALID
		}
		out.Target = &playv1.PuzzleOnSolve_Clue{Clue: &playv1.PuzzleClueTarget{ClueId: in.IDs.Ref("clue", t.GetClueId(), kind, name)}}
	default:
		return pkgv1.PackageProblemReason_PACKAGE_PROBLEM_REASON_INVALID
	}
	return 0
}
