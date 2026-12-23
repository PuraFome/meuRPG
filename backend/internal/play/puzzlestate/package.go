package puzzlestate

import (
	pkgv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaignpackage/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/campaignpackage"
)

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
