package heldmsg

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// ClosedBy says the detail of a refusal tells that what a held roll was for is closed: the session ended; the scene is not open or
// has no attempt left; the group check closed, was answered already or does not ask the character; or the puzzle was solved, stopped,
// archived, hidden, or has no hint left to try.
func ClosedBy(detail any) bool {
	switch b := detail.(type) {
	case *playv1.GameSessionBlocked:
		return b.GetReason() == playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_NO_OPEN_SESSION
	case *playv1.SceneBlocked:
		return slices.Contains(closedScenes, b.GetReason())
	case *playv1.PuzzleBlocked:
		return slices.Contains(closedPuzzles, b.GetReason())
	case *playv1.ContestBlocked:
		return slices.Contains(closedContests, b.GetReason())
	}
	return false
}

var closedScenes = []playv1.SceneBlockedReason{
	playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_NO_OPEN_SCENE,
	playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_ALREADY_ROLLED,
}

var closedPuzzles = []playv1.PuzzleBlockedReason{
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_OPEN_SESSION,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SOLVED,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_MORE_HINTS,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_STOPPED,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_HINT_CHECK,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_HINT_ALREADY_TRIED,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NOT_SHOWN,
	playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_ARCHIVED,
}

var closedContests = []playv1.ContestBlockedReason{
	playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_GROUP_CHECK_CLOSED,
	playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_ALREADY_ANSWERED,
	playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_IN_GROUP_CHECK,
}
