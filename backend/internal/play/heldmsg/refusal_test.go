package heldmsg

import (
	"errors"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestFinalMarksTheRefusalAndKeepsIt(t *testing.T) {
	t.Parallel()
	err := errors.New("gone")
	got := Final(err)
	if got.Error() != err.Error() || !errors.Is(got, err) {
		t.Errorf("Final(%v) = %v, want the same refusal", err, got)
	}
	if !IsFinal(got) || IsFinal(err) {
		t.Errorf("IsFinal() = %v for the marked and %v for the plain one, want true and false", IsFinal(got), IsFinal(err))
	}
}

func TestClosedByIsForWhatARollWasForClosing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		detail any
		want   bool
	}{
		{"the session ended", &playv1.GameSessionBlocked{Reason: playv1.GameSessionBlockedReason_GAME_SESSION_BLOCKED_REASON_NO_OPEN_SESSION}, true},
		{"the scene is not open", &playv1.SceneBlocked{Reason: playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_NO_OPEN_SCENE}, true},
		{"no attempt is left", &playv1.SceneBlocked{Reason: playv1.SceneBlockedReason_SCENE_BLOCKED_REASON_ALREADY_ROLLED}, false},
		{"the puzzle was solved", &playv1.PuzzleBlocked{Reason: playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SOLVED}, true},
		{"the group check closed", &playv1.ContestBlocked{Reason: playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_GROUP_CHECK_CLOSED}, true},
		{"answered already", &playv1.ContestBlocked{Reason: playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_ALREADY_ANSWERED}, false},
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
