package puzzlekind

import (
	"errors"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

func TestRiddleTextBounds(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in string
		ok bool
	}{
		"blank":       {"   ", false},
		"one":         {"a", true},
		"the longest": {strings.Repeat("é", maxRiddleText), true},
		"too long":    {strings.Repeat("é", maxRiddleText+1), false},
	} {
		_, err := riddleText(c.in)
		var r *RefusalError
		if c.ok != (err == nil) || (!c.ok && (!errors.As(err, &r) || r.Reason != playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_TEXT)) {
			t.Errorf("%s: riddleText error = %v", name, err)
		}
	}
}

func TestOfAndAll(t *testing.T) {
	t.Parallel()
	if Of(&playv1.PuzzleConfig{}) != nil {
		t.Error("Of a config with no kind is not nil")
	}
	seen := map[string]bool{}
	for _, k := range All {
		seen[k.Stored()] = true
	}
	if len(seen) != 6 {
		t.Errorf("All has %d stored names, want 6", len(seen))
	}
}
