package play

import (
	"errors"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/puzzlekind"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// What each kind of puzzle does is package puzzlekind; here is what joins it to the service's rows and errors. The riddle,
// the sequence and the cipher are told apart from the first three only by a move that can be wrong (judges), which the
// service handles for all kinds at once ("Ao errar").

// puzzleKind is a kind as the service holds it: a puzzlekind.Kind behind the seam, so that no caller sees a kind's
// refusal before it is the API's error. It is nil for a kind this server does not know.
type puzzleKind = *kindSeam

// kindSeam is the only way the service calls a kind: every method that can refuse passes its error through kindError.
type kindSeam struct{ k puzzlekind.Kind }

// kindOf finds the kind of a config, nil for a config with none or one this server does not know.
func kindOf(cfg *playv1.PuzzleConfig) puzzleKind {
	if k := puzzlekind.Of(cfg); k != nil {
		return &kindSeam{k}
	}
	return nil
}

func (s *kindSeam) id() playv1.PuzzleKind { return s.k.ID() }
func (s *kindSeam) stored() string        { return s.k.Stored() }
func (s *kindSeam) generates() bool       { return s.k.Generates() }
func (s *kindSeam) judges() bool          { return s.k.Judges() }
func (s *kindSeam) isSequence() bool      { _, ok := s.k.(puzzlekind.Sequence); return ok }

func (s *kindSeam) playerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig {
	return s.k.PlayerConfig(cfg)
}

func (s *kindSeam) symbols(cfg *playv1.PuzzleConfig) []*playv1.PuzzleSymbol { return s.k.Symbols(cfg) }

// puzzleBuilt is a puzzle's stored forms, checked.
type puzzleBuilt struct {
	config   *playv1.PuzzleConfig
	solution *playv1.PuzzleSolution
	start    *playv1.PuzzleState
	seed     int64
	// What every kind has the same (set by buildPuzzle, never by a kind): the hint
	// check, the split information and "Ao errar", checked.
	hintCheck *playv1.PuzzleHintCheck
	parts     []*playv1.PuzzlePart
	onWrong   *playv1.PuzzleOnWrong
}

// build has the kind check what the master wrote and return its stored forms.
func (s *kindSeam) build(in puzzleInput, seed int64) (puzzleBuilt, error) {
	b, err := s.k.Build(puzzlekind.Input{Config: in.config, Solution: in.solution, Start: in.start}, seed)
	if err != nil {
		return puzzleBuilt{}, kindError(err)
	}
	return puzzleBuilt{config: b.Config, solution: b.Solution, start: b.Start, seed: b.Seed}, nil
}

func (s *kindSeam) generate(d puzzleDef, seed int64) (*playv1.PuzzleState, error) {
	start, err := s.k.Generate(d.rules(), seed)
	return start, kindError(err)
}

func (s *kindSeam) move(d puzzleDef, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (puzzlekind.Outcome, error) {
	out, err := s.k.Move(d.rules(), state, mv)
	return out, kindError(err)
}

func (s *kindSeam) solved(d puzzleDef, state *playv1.PuzzleState) (bool, error) {
	solved, err := s.k.Solved(d.rules(), state)
	return solved, kindError(err)
}

func (s *kindSeam) minimum(d puzzleDef, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	least, err := s.k.Minimum(d.rules(), state)
	return least, kindError(err)
}

// rules is what a kind reads of the puzzle.
func (d puzzleDef) rules() puzzlekind.Def {
	return puzzlekind.Def{Config: d.config, Solution: d.solution}
}

// kindError turns a kind's refusal into the typed refusal the app reads; any other error, and nil, pass as they are.
func kindError(err error) error {
	var r *puzzlekind.RefusalError
	if errors.As(err, &r) {
		return puzzleInvalid(r.Reason, r.Field, r.Msg)
	}
	return err
}

// rulesError is the typed refusal of an error of package rules/puzzle that no kind returned. field is the request field to blame.
func rulesError(err error, field string) error {
	return kindError(puzzlekind.RulesError(err, field))
}

// sequenceGate: a sequence is struck only after the master has played it, and not while it
// plays: what the players repeat is what they watched.
func sequenceGate(d puzzleDef, run playdb.PuzzleRun, now time.Time) error {
	if run.Plays == 0 {
		return puzzleBlocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SEQUENCE_NOT_PLAYED, "the master has not played the sequence yet")
	}
	if playing, _ := sequencePlaying(d, run, now); playing {
		return puzzleBlocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_SEQUENCE_PLAYING, "the sequence is being played")
	}
	return nil
}

// sequencePlaying says whether a play is running at now, and how many steps it has
// revealed (the first at once) and how long until the next change.
func sequencePlaying(d puzzleDef, run playdb.PuzzleRun, now time.Time) (bool, sequenceReveal) {
	n := len(d.solution.GetSequence().GetSteps())
	if run.PlayStartedAt == nil || n == 0 {
		return false, sequenceReveal{}
	}
	shown, playing, next := puzzle.SequencePlayback(n, now.Sub(*run.PlayStartedAt))
	return playing, sequenceReveal{shown: shown, next: next}
}

// sequenceReveal is how far a play has gone.
type sequenceReveal struct {
	shown int
	next  time.Duration
}
