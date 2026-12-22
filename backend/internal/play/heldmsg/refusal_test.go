package heldmsg

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestClosedByIsForWhatARollWasForClosing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		detail any
		want   bool
	}{
		{"the session ended", &playv1.GameSessionBlocked{Reason: playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_NO_OPEN_SESSION}, true},
		{"the scene is not open", &playv1.SceneBlocked{Reason: playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_NO_OPEN_SCENE}, true},
		{"no attempt is left", &playv1.SceneBlocked{Reason: playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_ALREADY_ROLLED}, true},
		{"the puzzle was solved", &playv1.PuzzleBlocked{Reason: playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SOLVED}, true},
		{"the group check closed", &playv1.ContestBlocked{Reason: playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_GROUP_CHECK_CLOSED}, true},
		{"answered already", &playv1.ContestBlocked{Reason: playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_ALREADY_ANSWERED}, true},
		{"not asked of the character", &playv1.ContestBlocked{Reason: playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_IN_GROUP_CHECK}, true},
		{"a hint was tried", &playv1.PuzzleBlocked{Reason: playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_HINT_ALREADY_TRIED}, true},
		{"a reason of no closing", &playv1.PuzzleBlocked{}, false},
		{"another detail", "other", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ClosedBy(tc.detail); got != tc.want {
				t.Errorf("ClosedBy(%v) = %v, want %v", tc.detail, got, tc.want)
			}
		})
	}
}
