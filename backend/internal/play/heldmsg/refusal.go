package heldmsg

import (
	"errors"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// finalRefusal marks a refusal no later try can pass. It adds nothing to the message and unwraps to the refusal, so the wire reads
// as without it.
type finalRefusal struct{ error }

// Unwrap is the refusal the mark is on.
func (f finalRefusal) Unwrap() error { return f.error }

// Final marks a refusal as one no later try can pass: what waits for it is dropped.
func Final(refusal error) error { return finalRefusal{refusal} }

// IsFinal says the refusal is marked by Final.
func IsFinal(err error) bool {
	_, final := errors.AsType[finalRefusal](err)
	return final
}

// ClosedBy says the detail of a refusal tells that what a held roll was for is closed: the session ended, the scene is not open,
// the group check closed or the puzzle solved.
func ClosedBy(detail any) bool {
	switch b := detail.(type) {
	case *playv1.GameSessionBlocked:
		return b.GetReason() == playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_NO_OPEN_SESSION
	case *playv1.SceneBlocked:
		return b.GetReason() == playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_NO_OPEN_SCENE
	case *playv1.PuzzleBlocked:
		return b.GetReason() == playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_OPEN_SESSION || b.GetReason() == playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SOLVED
	case *playv1.ContestBlocked:
		return b.GetReason() == playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_GROUP_CHECK_CLOSED
	}
	return false
}
