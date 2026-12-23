package play

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/puzzlekind"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// assertPuzzleInvalid fails unless err is the invalid_argument with the PuzzleInvalid detail.
func assertPuzzleInvalid(t *testing.T, call string, err error) {
	t.Helper()
	var ce *connect.Error
	if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument || len(ce.Details()) != 1 {
		t.Errorf("%s: error %v, want invalid_argument with one detail", call, err)
		return
	}
	detail, detailErr := ce.Details()[0].Value()
	if got, ok := detail.(*playv1.PuzzleInvalid); detailErr != nil || !ok || got.GetReason() == 0 || got.GetField() == "" {
		t.Errorf("%s: detail %v (%v), want a PuzzleInvalid with its reason and field", call, detail, detailErr)
	}
}

// Every refusal of a kind reaches the service's callers as the API's error. It needs no database.
func TestPuzzleKindRefusalsReachTheCallersAsAPIErrors(t *testing.T) {
	t.Parallel()
	empty, state, mv := puzzleDef{}, &playv1.PuzzleState{}, &playv1.PuzzleMove{}
	for _, raw := range puzzlekind.All {
		k, name := kindByStored(raw.Stored()), raw.Stored()
		d := puzzleDef{kind: k}

		_, err := k.build(puzzleInput{config: &playv1.PuzzleConfig{}}, 1)
		assertPuzzleInvalid(t, name+" build", err)
		_, err = k.move(empty, state, mv)
		assertPuzzleInvalid(t, name+" move", err)
		_, _, err = playMove(d, playdb.PuzzleRun{State: toJSON(state)}, mv)
		assertPuzzleInvalid(t, name+" playMove", err)

		// The riddle and the cipher leave nothing in the state to read.
		if name != "riddle" && name != "cipher" {
			_, err = k.solved(empty, state)
			assertPuzzleInvalid(t, name+" solved", err)
			_, err = k.minimum(empty, state)
			assertPuzzleInvalid(t, name+" minimum", err)
			_, err = fromBuilt(k, puzzleInput{}, puzzleBuilt{start: state}, "", nil)
			assertPuzzleInvalid(t, name+" fromBuilt", err)
		}
		if k.generates() {
			_, err = k.generate(empty, 1)
			assertPuzzleInvalid(t, name+" generate", err)
		}
	}
	assertPuzzleInvalid(t, "rulesError", rulesError(puzzle.ErrCipher, "solution.cipher"))
}
