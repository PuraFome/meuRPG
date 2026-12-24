package play

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/puzzlekinds"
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
	for _, name := range []string{"lights", "lock", "pillars", "riddle", "sequence", "cipher"} {
		k := puzzlekinds.ByStored(name)
		d := puzzleDef{kind: k}

		_, err := k.Build(puzzleInput{config: &playv1.PuzzleConfig{}}.ofKind(), 1)
		assertPuzzleInvalid(t, name+" build", puzzleRefused(err))
		_, err = k.Move(empty.ofKind(), state, mv)
		assertPuzzleInvalid(t, name+" move", puzzleRefused(err))
		_, _, err = playMove(d, playdb.PuzzleRun{State: toJSON(state)}, mv)
		assertPuzzleInvalid(t, name+" playMove", err)

		// The riddle and the cipher leave nothing in the state to read.
		if name != "riddle" && name != "cipher" {
			_, err = k.Solved(empty.ofKind(), state)
			assertPuzzleInvalid(t, name+" solved", puzzleRefused(err))
			_, err = k.Minimum(empty.ofKind(), state)
			assertPuzzleInvalid(t, name+" minimum", puzzleRefused(err))
			_, err = fromBuilt(k, puzzleInput{}, puzzlekinds.Built{Start: state}, "", nil)
			assertPuzzleInvalid(t, name+" fromBuilt", err)
		}
		if k.Generates() {
			_, err = k.Generate(empty.ofKind(), 1)
			assertPuzzleInvalid(t, name+" generate", puzzleRefused(err))
		}
	}
	assertPuzzleInvalid(t, "RulesError", puzzleRefused(puzzlekinds.RulesError(puzzle.ErrCipher, "solution.cipher")))
}
