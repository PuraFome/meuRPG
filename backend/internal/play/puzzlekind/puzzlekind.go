// Package puzzlekind is what each kind of puzzle does, over the API's own messages: how to check what the master wrote,
// how to start it, what a move does, when it is solved and what the fewest moves are. It reads no session and no row:
// package play keeps the puzzles and their runs, and turns a RefusalError into the API's error.
package puzzlekind

import (
	"errors"
	"fmt"
	"math/bits"
	"slices"
	"strings"
	"unicode/utf8"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// Input is what the master wrote of a puzzle that its kind checks.
type Input struct {
	Config   *playv1.PuzzleConfig
	Solution *playv1.PuzzleSolution
	Start    *playv1.PuzzleState
}

// Def is what a kind reads of a stored puzzle.
type Def struct {
	Config   *playv1.PuzzleConfig
	Solution *playv1.PuzzleSolution
}

// Built is a puzzle's stored forms, checked.
type Built struct {
	Config   *playv1.PuzzleConfig
	Solution *playv1.PuzzleSolution
	Start    *playv1.PuzzleState
	Seed     int64
}

// RefusalError is what a kind refuses of a request: the reason the app reads, the request field to blame and the text.
type RefusalError struct {
	Reason     playv1.PuzzleInvalidReason
	Field, Msg string
}

// Error is the text of the refusal.
func (r *RefusalError) Error() string { return r.Msg }

func refuse(reason playv1.PuzzleInvalidReason, field, msg string) error {
	return &RefusalError{Reason: reason, Field: field, Msg: msg}
}

func clamp32(n, lo, hi int) int32 { return conv.Int32(min(max(n, lo), hi)) }

// riddleText trims a riddle and checks its length in characters.
func riddleText(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(text); n < 1 || n > maxRiddleText {
		return "", refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_TEXT, "config.riddle.text", fmt.Sprintf("config.riddle.text must have 1 to %d characters", maxRiddleText))
	}
	return text, nil
}

// A Kind is everything the service needs to know about one kind of puzzle:
// how to check what the master wrote, how to start it, what a move does, when it is
// solved and what the fewest moves are. The rest of the service (storage, runs,
// idempotency, "Ao resolver", the hints, who sees what) never looks inside a kind.
// The riddle, the sequence and the cipher are three more types here and
// three more cases in Of and three more entries in All: what makes them different from the
// first three is only that a move can be wrong (judges), which the rest of the service
// handles for all kinds at once ("Ao errar").
type Kind interface {
	// ID is the kind as the API names it.
	ID() playv1.PuzzleKind
	// Stored is the kind as puzzles.kind keeps it.
	Stored() string
	// Generates says whether the start is drawn from a seed (lights, pillars) or is
	// the master's choice (the lock).
	Generates() bool
	// Build checks what the master wrote and returns its stored forms: the start is
	// drawn from seed when the kind generates it, and taken from in.Start otherwise.
	Build(in Input, seed int64) (Built, error)
	// Generate draws a start for the seed from a built puzzle (never for a kind that
	// does not generate).
	Generate(d Def, seed int64) (*playv1.PuzzleState, error)
	// Judges says whether a move of this kind can be wrong (an answer, a bell). The
	// lights, the lock and the pillars cannot: whatever a player does is a move toward
	// the solution or away from it, never a mistake. A trap and the attempts of "Ao
	// errar" only make sense for a kind that judges.
	Judges() bool
	// Move applies a move to the state and returns the new state, what changed (the
	// indices of the cells, wheels or pillars) and, for a kind that judges, whether the
	// move was wrong. It is a pure function of the two: for the kinds that move
	// relatively, a replay in any order gives the same state.
	Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error)
	// Solved says whether the state is the solution.
	Solved(d Def, state *playv1.PuzzleState) (bool, error)
	// Minimum is the fewest moves from the state, and one way to make them.
	Minimum(d Def, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error)
	// PlayerConfig is the config as a player may read it.
	PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig
	// Symbols are the faces of the wheels or the pillars, in turning order.
	Symbols(cfg *playv1.PuzzleConfig) []*playv1.PuzzleSymbol
}

// Outcome is what a move did: the state it left, what changed in it, and, for a
// kind that judges, whether it was wrong and, for the sequence, which step it was for
// (from 1).
type Outcome struct {
	State   *playv1.PuzzleState
	Changed []int32
	Wrong   bool
	Step    int32
	// Solved is set by a kind whose answer is judged on the move itself, not left in the
	// state (the riddle and the cipher: a right answer solves it, and the state has
	// nowhere to say so). The other kinds are solved when Solved(state) says so.
	Solved bool
}

// Of finds the kind of a config, nil for a config with none or one this server
// does not know.
func Of(cfg *playv1.PuzzleConfig) Kind {
	switch cfg.GetKind().(type) {
	case *playv1.PuzzleConfig_Lights:
		return Lights{}
	case *playv1.PuzzleConfig_Lock:
		return Lock{}
	case *playv1.PuzzleConfig_Pillars:
		return Pillars{}
	case *playv1.PuzzleConfig_Riddle:
		return Riddle{}
	case *playv1.PuzzleConfig_Sequence:
		return Sequence{}
	case *playv1.PuzzleConfig_Cipher:
		return Cipher{}
	}
	return nil
}

// All is every kind, for finding one by its stored name.
var All = []Kind{Lights{}, Lock{}, Pillars{}, Riddle{}, Sequence{}, Cipher{}}

// RulesError turns an error of package rules/puzzle into the typed refusal the app
// reads. field is the request field to blame.
func RulesError(err error, field string) error {
	var reason playv1.PuzzleInvalidReason
	switch {
	case errors.Is(err, puzzle.ErrSize):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_SIZE
	case errors.Is(err, puzzle.ErrSymbols):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_SYMBOLS
	case errors.Is(err, puzzle.ErrLinks):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_LINKS
	case errors.Is(err, puzzle.ErrSolved):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_START_SOLVED
	case errors.Is(err, puzzle.ErrUnsolvable):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_UNSOLVABLE
	case errors.Is(err, puzzle.ErrMove):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_MOVE
	case errors.Is(err, puzzle.ErrAnswers):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_ANSWERS
	case errors.Is(err, puzzle.ErrCipher):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_CIPHER
	case errors.Is(err, puzzle.ErrSequence):
		reason = playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_SYMBOLS
	default:
		return err
	}
	return refuse(reason, field, err.Error())
}

func wrongKind(field string) error {
	return refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, field, field+" is not of the puzzle's kind")
}

// seedOf is the generator's seed for a stored one (bit for bit).
func seedOf(seed int64) uint64 { return uint64(seed) } //nolint:gosec // the seed is only a number to start the generator

func int32s(in []int) []int32 {
	out := make([]int32, len(in))
	for i, v := range in {
		out[i] = clamp32(v, 0, 1<<20)
	}
	return out
}

func ints(in []int32) []int {
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

func symbolsOf(in []puzzle.Symbol) []*playv1.PuzzleSymbol {
	out := make([]*playv1.PuzzleSymbol, len(in))
	for i, s := range in {
		out[i] = &playv1.PuzzleSymbol{Key: s.Key, NamePt: s.NamePT}
	}
	return out
}

// --- "Apagar as luzes" ---

// Lights is "Apagar as luzes": a square board where a press turns a cell and its neighbors.
type Lights struct{}

// ID is PUZZLE_KIND_LIGHTS.
func (Lights) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_LIGHTS }

// Stored is "lights".
func (Lights) Stored() string { return "lights" }

// Generates is true: the board is drawn from the seed.
func (Lights) Generates() bool { return true }

func lightsSize(cfg *playv1.PuzzleConfig) int { return int(cfg.GetLights().GetSize()) }

func lightsState(n int, state uint64) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Lights{Lights: &playv1.LightsState{Lit: puzzle.LightsToBools(n, state)}}}
}

// lightsBits reads the board of a state.
func lightsBits(n int, state *playv1.PuzzleState) (uint64, error) {
	if state.GetLights() == nil {
		return 0, wrongKind("state")
	}
	bitsOf, err := puzzle.LightsFromBools(n, state.GetLights().GetLit())
	if err != nil {
		return 0, RulesError(err, "state")
	}
	return bitsOf, nil
}

// Build checks the size and draws the starting board from seed; the master writes no solution.
func (k Lights) Build(in Input, seed int64) (Built, error) {
	if in.Config.GetLights() == nil {
		return Built{}, wrongKind("config")
	}
	n := lightsSize(in.Config)
	start, err := puzzle.LightsStart(n, seedOf(seed))
	if err != nil {
		return Built{}, RulesError(err, "config.lights.size")
	}
	return Built{
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Lights{Lights: &playv1.LightsConfig{Size: in.Config.GetLights().GetSize()}}},
		Solution: &playv1.PuzzleSolution{},
		Start:    lightsState(n, start),
		Seed:     seed,
	}, nil
}

// Generate draws another starting board for the seed.
func (Lights) Generate(d Def, seed int64) (*playv1.PuzzleState, error) {
	n := lightsSize(d.Config)
	start, err := puzzle.LightsStart(n, seedOf(seed))
	if err != nil {
		return nil, RulesError(err, "config.lights.size")
	}
	return lightsState(n, start), nil
}

// Judges is false: a press is never a mistake.
func (Lights) Judges() bool { return false }

// Move presses a cell and lists the cells that changed.
func (Lights) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetLights() == nil {
		return Outcome{}, wrongKind("move")
	}
	n := lightsSize(d.Config)
	cur, err := lightsBits(n, state)
	if err != nil {
		return Outcome{}, err
	}
	next, changed, err := puzzle.LightsPress(n, cur, int(mv.GetLights().GetRow()), int(mv.GetLights().GetCol()))
	if err != nil {
		return Outcome{}, RulesError(err, "move.lights")
	}
	var cells []int32
	for i := range n * n {
		if changed>>i&1 == 1 {
			cells = append(cells, clamp32(i, 0, 1<<20))
		}
	}
	return Outcome{State: lightsState(n, next), Changed: cells}, nil
}

// Solved says whether every light is out.
func (Lights) Solved(d Def, state *playv1.PuzzleState) (bool, error) {
	cur, err := lightsBits(lightsSize(d.Config), state)
	return puzzle.LightsSolved(cur), err
}

// Minimum is the fewest presses that put every light out, and the cells to press.
func (Lights) Minimum(d Def, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	n := lightsSize(d.Config)
	cur, err := lightsBits(n, state)
	if err != nil {
		return nil, err
	}
	sol, ok, err := puzzle.LightsMinimum(n, cur)
	if err != nil {
		return nil, RulesError(err, "config.lights.size")
	}
	out := &playv1.PuzzleMinimum{Solvable: ok}
	if !ok {
		return out, nil
	}
	out.Moves = clamp32(sol.Presses, 0, 64)
	for i := range n * n {
		if sol.Cells>>i&1 == 1 {
			out.Path = append(out.Path, &playv1.PuzzleMove{Kind: &playv1.PuzzleMove_Lights{Lights: &playv1.LightsMove{Row: clamp32(i/n, 0, 7), Col: clamp32(i%n, 0, 7)}}})
		}
	}
	if bits.OnesCount64(sol.Cells) != sol.Presses {
		return nil, fmt.Errorf("play: a minimum of %d presses names %d cells", sol.Presses, bits.OnesCount64(sol.Cells))
	}
	return out, nil
}

// PlayerConfig is the whole config: the size hides nothing.
func (Lights) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig { return cfg }

// Symbols is nil: the board has no faces.
func (Lights) Symbols(*playv1.PuzzleConfig) []*playv1.PuzzleSymbol { return nil }

// --- the combination lock ---

// Lock is the combination lock: wheels of digits, letters or runes turned one step at a time.
type Lock struct{}

// ID is PUZZLE_KIND_LOCK.
func (Lock) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_LOCK }

// Stored is "lock".
func (Lock) Stored() string { return "lock" }

// Generates is false: the master chooses the start.
func (Lock) Generates() bool { return false }

func lockAlphabet(cfg *playv1.PuzzleConfig) puzzle.Alphabet {
	switch cfg.GetLock().GetAlphabet() {
	case playv1.PuzzleAlphabet_PUZZLE_ALPHABET_DIGITS:
		return puzzle.Digits
	case playv1.PuzzleAlphabet_PUZZLE_ALPHABET_LETTERS:
		return puzzle.Letters
	case playv1.PuzzleAlphabet_PUZZLE_ALPHABET_RUNES:
		return puzzle.Runes
	}
	return 0
}

func lockState(wheels []int) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Lock{Lock: &playv1.LockState{Wheels: int32s(wheels)}}}
}

// Build checks the wheels, the alphabet, the solution and the start the master wrote.
func (Lock) Build(in Input, _ int64) (Built, error) {
	cfg := in.Config.GetLock()
	if cfg == nil {
		return Built{}, wrongKind("config")
	}
	if in.Solution.GetLock() == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "solution", "a lock needs its solution")
	}
	if in.Start.GetLock() == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "start", "a lock needs its start")
	}
	solution, start := ints(in.Solution.GetLock().GetWheels()), ints(in.Start.GetLock().GetWheels())
	if err := puzzle.ValidateLock(int(cfg.GetWheels()), lockAlphabet(in.Config), solution, start); err != nil {
		field := "config.lock"
		switch {
		case errors.Is(err, puzzle.ErrSolved):
			field = "start"
		case errors.Is(err, puzzle.ErrSymbols):
			field = "solution"
		}
		return Built{}, RulesError(err, field)
	}
	return Built{
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Lock{Lock: &playv1.LockConfig{Wheels: cfg.GetWheels(), Alphabet: cfg.GetAlphabet()}}},
		Solution: &playv1.PuzzleSolution{Kind: &playv1.PuzzleSolution_Lock{Lock: &playv1.LockSolution{Wheels: in.Solution.GetLock().GetWheels()}}},
		Start:    lockState(start),
	}, nil
}

// Generate is always an error: a lock has no generated start.
func (Lock) Generate(Def, int64) (*playv1.PuzzleState, error) {
	return nil, errors.New("play: a lock has no generated start")
}

// Judges is false: a turn is never a mistake.
func (Lock) Judges() bool { return false }

// Move turns one wheel by one step.
func (Lock) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetLock() == nil {
		return Outcome{}, wrongKind("move")
	}
	if state.GetLock() == nil {
		return Outcome{}, wrongKind("state")
	}
	next, err := puzzle.LockTurn(lockAlphabet(d.Config), ints(state.GetLock().GetWheels()), int(mv.GetLock().GetWheel()), int(mv.GetLock().GetDelta()))
	if err != nil {
		return Outcome{}, RulesError(err, "move.lock")
	}
	return Outcome{State: lockState(next), Changed: []int32{mv.GetLock().GetWheel()}}, nil
}

// Solved says whether the wheels show the solution.
func (Lock) Solved(d Def, state *playv1.PuzzleState) (bool, error) {
	if state.GetLock() == nil || d.Solution.GetLock() == nil {
		return false, wrongKind("state")
	}
	return puzzle.LockSolved(ints(state.GetLock().GetWheels()), ints(d.Solution.GetLock().GetWheels())), nil
}

// Minimum is the fewest turns to the solution, and one way to make them.
func (Lock) Minimum(d Def, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	if state.GetLock() == nil || d.Solution.GetLock() == nil {
		return nil, wrongKind("state")
	}
	moves, path := puzzle.LockMinimum(lockAlphabet(d.Config), ints(state.GetLock().GetWheels()), ints(d.Solution.GetLock().GetWheels()))
	out := &playv1.PuzzleMinimum{Solvable: true, Moves: clamp32(moves, 0, 1<<20)}
	for _, st := range path {
		out.Path = append(out.Path, &playv1.PuzzleMove{Kind: &playv1.PuzzleMove_Lock{Lock: &playv1.LockMove{Wheel: clamp32(st.Wheel, 0, 6), Delta: clamp32(st.Delta, -1, 1)}}})
	}
	return out, nil
}

// PlayerConfig is the whole config: the solution is not part of it.
func (Lock) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig { return cfg }

// Symbols are the faces of the alphabet, in turning order.
func (Lock) Symbols(cfg *playv1.PuzzleConfig) []*playv1.PuzzleSymbol {
	return symbolsOf(lockAlphabet(cfg).Symbols())
}

// --- the turning symbols ---

// Pillars is the turning symbols: pillars that turn, some of them together, until they match the mural.
type Pillars struct{}

// ID is PUZZLE_KIND_PILLARS.
func (Pillars) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_PILLARS }

// Stored is "pillars".
func (Pillars) Stored() string { return "pillars" }

// Generates is true: the start is drawn from the seed, away from the mural.
func (Pillars) Generates() bool { return true }

// pillarsRules is the rules package's view of a config.
func pillarsRules(cfg *playv1.PuzzleConfig) puzzle.Pillars {
	c := cfg.GetPillars()
	p := puzzle.Pillars{Count: int(c.GetPillars()), Glyphs: int(c.GetSymbols())}
	for _, l := range c.GetLinks() {
		p.Links = append(p.Links, ints(l.GetAlsoTurns()))
	}
	return p
}

func pillarsState(state []int) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Pillars{Pillars: &playv1.PillarsState{Pillars: int32s(state)}}}
}

// Build checks the links and the mural, draws a start from seed and makes sure it can be solved.
func (Pillars) Build(in Input, seed int64) (Built, error) {
	cfg := in.Config.GetPillars()
	if cfg == nil {
		return Built{}, wrongKind("config")
	}
	if in.Solution.GetPillars() == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "solution", "the pillars need their mural")
	}
	p := pillarsRules(in.Config)
	if err := p.Validate(); err != nil {
		field := "config.pillars"
		if errors.Is(err, puzzle.ErrLinks) {
			field = "config.pillars.links"
		}
		return Built{}, RulesError(err, field)
	}
	target := ints(in.Solution.GetPillars().GetPillars())
	if err := p.CheckState(target); err != nil {
		return Built{}, RulesError(err, "solution")
	}
	start, err := p.Start(target, seedOf(seed))
	if err != nil {
		return Built{}, RulesError(err, "config.pillars")
	}
	if _, _, ok, err := p.Minimum(start, target); err != nil || !ok {
		return Built{}, RulesError(errors.Join(puzzle.ErrUnsolvable, err), "solution")
	}
	links := make([]*playv1.PillarLinks, len(cfg.GetLinks()))
	for i, l := range cfg.GetLinks() {
		links[i] = &playv1.PillarLinks{AlsoTurns: slices.Clone(l.GetAlsoTurns())}
	}
	return Built{
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Pillars{Pillars: &playv1.PillarsConfig{Pillars: cfg.GetPillars(), Symbols: cfg.GetSymbols(), Links: links}}},
		Solution: &playv1.PuzzleSolution{Kind: &playv1.PuzzleSolution_Pillars{Pillars: &playv1.PillarsSolution{Pillars: slices.Clone(in.Solution.GetPillars().GetPillars())}}},
		Start:    pillarsState(start),
		Seed:     seed,
	}, nil
}

// Generate draws another solvable start for the seed.
func (Pillars) Generate(d Def, seed int64) (*playv1.PuzzleState, error) {
	start, err := pillarsRules(d.Config).Start(ints(d.Solution.GetPillars().GetPillars()), seedOf(seed))
	if err != nil {
		return nil, RulesError(err, "config.pillars")
	}
	return pillarsState(start), nil
}

// Judges is false: a turn is never a mistake.
func (Pillars) Judges() bool { return false }

// Move turns a pillar, and the ones linked to it.
func (Pillars) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetPillars() == nil {
		return Outcome{}, wrongKind("move")
	}
	if state.GetPillars() == nil {
		return Outcome{}, wrongKind("state")
	}
	next, changed, err := pillarsRules(d.Config).Turn(ints(state.GetPillars().GetPillars()), int(mv.GetPillars().GetPillar()), int(mv.GetPillars().GetDelta()))
	if err != nil {
		return Outcome{}, RulesError(err, "move.pillars")
	}
	return Outcome{State: pillarsState(next), Changed: int32s(changed)}, nil
}

// Solved says whether the pillars match the mural.
func (Pillars) Solved(d Def, state *playv1.PuzzleState) (bool, error) {
	if state.GetPillars() == nil || d.Solution.GetPillars() == nil {
		return false, wrongKind("state")
	}
	return puzzle.PillarsSolved(ints(state.GetPillars().GetPillars()), ints(d.Solution.GetPillars().GetPillars())), nil
}

// Minimum is the fewest turns to the mural, or says there is no way.
func (Pillars) Minimum(d Def, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	if state.GetPillars() == nil || d.Solution.GetPillars() == nil {
		return nil, wrongKind("state")
	}
	moves, path, ok, err := pillarsRules(d.Config).Minimum(ints(state.GetPillars().GetPillars()), ints(d.Solution.GetPillars().GetPillars()))
	if err != nil {
		return nil, RulesError(err, "config.pillars")
	}
	out := &playv1.PuzzleMinimum{Solvable: ok}
	if !ok {
		return out, nil
	}
	out.Moves = clamp32(moves, 0, 1<<20)
	for _, st := range path {
		out.Path = append(out.Path, &playv1.PuzzleMove{Kind: &playv1.PuzzleMove_Pillars{Pillars: &playv1.PillarsMove{Pillar: clamp32(st.Pillar, 0, 6), Delta: clamp32(st.Delta, -1, 1)}}})
	}
	return out, nil
}

// PlayerConfig keeps the links: the players read how the pillars turn together
// ("Girar um pilar gira também o da esquerda e o da direita", artboard E10-06), as
// they read the mural; the challenge is the moves, not guessing the rules.
func (Pillars) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig { return cfg }

// Symbols are the glyphs on the pillars, in turning order.
func (Pillars) Symbols(cfg *playv1.PuzzleConfig) []*playv1.PuzzleSymbol {
	return symbolsOf(puzzle.Glyphs(int(cfg.GetPillars().GetSymbols())))
}

// --- the riddle ---

// Riddle is the riddle: a text the players answer by typing.
type Riddle struct{}

// ID is PUZZLE_KIND_RIDDLE.
func (Riddle) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_RIDDLE }

// Stored is "riddle".
func (Riddle) Stored() string { return "riddle" }

// Generates is false: the master writes the riddle.
func (Riddle) Generates() bool { return false }

// Judges is true: an answer can be wrong.
func (Riddle) Judges() bool { return true }

// maxRiddleText is the longest riddle, in characters.
const maxRiddleText = 500

func riddleState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Riddle{Riddle: &playv1.RiddleState{}}}
}

// Build checks the text and the accepted answers, and trims them.
func (Riddle) Build(in Input, _ int64) (Built, error) {
	cfg := in.Config.GetRiddle()
	if cfg == nil {
		return Built{}, wrongKind("config")
	}
	if in.Solution.GetRiddle() == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "solution", "a riddle needs its answers")
	}
	text, err := riddleText(cfg.GetText())
	if err != nil {
		return Built{}, err
	}
	answers := in.Solution.GetRiddle().GetAnswers()
	if err := puzzle.ValidateAnswers(answers); err != nil {
		return Built{}, RulesError(err, "solution.riddle.answers")
	}
	trimmed := make([]string, len(answers))
	for i, a := range answers {
		trimmed[i] = strings.TrimSpace(a)
	}
	return Built{
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Riddle{Riddle: &playv1.RiddleConfig{Text: text}}},
		Solution: &playv1.PuzzleSolution{Kind: &playv1.PuzzleSolution_Riddle{Riddle: &playv1.RiddleSolution{Answers: trimmed}}},
		Start:    riddleState(),
	}, nil
}

// Generate is always an error: a riddle has no generated start.
func (Riddle) Generate(Def, int64) (*playv1.PuzzleState, error) {
	return nil, errors.New("play: a riddle has no generated start")
}

// typedText checks what a player typed: 1 to MaxTyped characters. It names the move's
// field, never the text.
func typedText(raw, field string) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(raw)); n < 1 || n > puzzle.MaxTyped {
		return refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_MOVE, field, fmt.Sprintf("%s must have 1 to %d characters", field, puzzle.MaxTyped))
	}
	return nil
}

// Move judges a typed answer: the right one solves the riddle.
func (Riddle) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetRiddle() == nil {
		return Outcome{}, wrongKind("move")
	}
	if state.GetRiddle() == nil || d.Solution.GetRiddle() == nil {
		return Outcome{}, wrongKind("state")
	}
	if err := typedText(mv.GetRiddle().GetAnswer(), "move.riddle.answer"); err != nil {
		return Outcome{}, err
	}
	right := puzzle.Matches(d.Solution.GetRiddle().GetAnswers(), mv.GetRiddle().GetAnswer())
	return Outcome{State: state, Wrong: !right, Solved: right}, nil
}

// Solved is always false: the riddle's state is empty, and a right answer says so in
// the move's outcome.
func (Riddle) Solved(_ Def, _ *playv1.PuzzleState) (bool, error) { return false, nil }

// Minimum is one move: the right answer.
func (Riddle) Minimum(_ Def, _ *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	return &playv1.PuzzleMinimum{Solvable: true, Moves: 1}, nil
}

// PlayerConfig is the whole config: the answers are not part of it.
func (Riddle) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig { return cfg }

// Symbols is nil: the riddle has no faces.
func (Riddle) Symbols(*playv1.PuzzleConfig) []*playv1.PuzzleSymbol { return nil }

// --- the sequence ---

// Sequence is the sequence: bells the players strike in the order the master played.
type Sequence struct{}

// ID is PUZZLE_KIND_SEQUENCE.
func (Sequence) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_SEQUENCE }

// Stored is "sequence".
func (Sequence) Stored() string { return "sequence" }

// Generates is false: the master writes the steps.
func (Sequence) Generates() bool { return false }

// Judges is true: a bell can be the wrong one.
func (Sequence) Judges() bool { return true }

func sequenceState(progress int) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Sequence{Sequence: &playv1.SequenceState{Progress: clamp32(progress, 0, puzzle.MaxSteps)}}}
}

// Build checks the bells and the steps the master wrote; the config takes its number of steps from them.
func (Sequence) Build(in Input, _ int64) (Built, error) {
	cfg := in.Config.GetSequence()
	if cfg == nil {
		return Built{}, wrongKind("config")
	}
	if in.Solution.GetSequence() == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "solution", "a sequence needs its steps")
	}
	steps := ints(in.Solution.GetSequence().GetSteps())
	if err := puzzle.ValidateSequence(int(cfg.GetBells()), steps); err != nil {
		field := "config.sequence.bells"
		switch {
		case errors.Is(err, puzzle.ErrSymbols), errors.Is(err, puzzle.ErrSequence):
			field = "solution.sequence.steps"
		case len(steps) < puzzle.MinSteps || len(steps) > puzzle.MaxSteps:
			field = "solution.sequence.steps"
		}
		return Built{}, RulesError(err, field)
	}
	return Built{
		// The number of steps is the solution's: whatever the request said is ignored.
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Sequence{Sequence: &playv1.SequenceConfig{Bells: cfg.GetBells(), Steps: clamp32(len(steps), 0, puzzle.MaxSteps)}}},
		Solution: &playv1.PuzzleSolution{Kind: &playv1.PuzzleSolution_Sequence{Sequence: &playv1.SequenceSolution{Steps: slices.Clone(in.Solution.GetSequence().GetSteps())}}},
		Start:    sequenceState(0),
	}, nil
}

// Generate is always an error: a sequence has no generated start.
func (Sequence) Generate(Def, int64) (*playv1.PuzzleState, error) {
	return nil, errors.New("play: a sequence has no generated start")
}

// Move strikes a bell and says whether it was the next step.
func (Sequence) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetSequence() == nil {
		return Outcome{}, wrongKind("move")
	}
	if state.GetSequence() == nil || d.Solution.GetSequence() == nil {
		return Outcome{}, wrongKind("state")
	}
	steps := ints(d.Solution.GetSequence().GetSteps())
	bell := int(mv.GetSequence().GetBell())
	if bell < 0 || bell >= int(d.Config.GetSequence().GetBells()) {
		return Outcome{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_MOVE, "move.sequence.bell", "move.sequence.bell is not one of the bells")
	}
	next, wrong, _, step, err := puzzle.SequenceStrike(steps, int(state.GetSequence().GetProgress()), bell)
	if err != nil {
		return Outcome{}, RulesError(err, "move.sequence")
	}
	return Outcome{State: sequenceState(next), Wrong: wrong, Step: clamp32(step, 0, puzzle.MaxSteps)}, nil
}

// Solved says whether every step was struck.
func (Sequence) Solved(d Def, state *playv1.PuzzleState) (bool, error) {
	if state.GetSequence() == nil || d.Solution.GetSequence() == nil {
		return false, wrongKind("state")
	}
	return int(state.GetSequence().GetProgress()) >= len(d.Solution.GetSequence().GetSteps()), nil
}

// Minimum is the bells still to strike, in order.
func (Sequence) Minimum(d Def, state *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	if state.GetSequence() == nil || d.Solution.GetSequence() == nil {
		return nil, wrongKind("state")
	}
	steps := d.Solution.GetSequence().GetSteps()
	done := min(max(int(state.GetSequence().GetProgress()), 0), len(steps))
	out := &playv1.PuzzleMinimum{Solvable: true, Moves: clamp32(len(steps)-done, 0, puzzle.MaxSteps)}
	for _, b := range steps[done:] {
		out.Path = append(out.Path, &playv1.PuzzleMove{Kind: &playv1.PuzzleMove_Sequence{Sequence: &playv1.SequenceMove{Bell: b}}})
	}
	return out, nil
}

// PlayerConfig is the whole config: the steps are not part of it.
func (Sequence) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig { return cfg }

// Symbols are the faces of the bells.
func (Sequence) Symbols(cfg *playv1.PuzzleConfig) []*playv1.PuzzleSymbol {
	return symbolsOf(puzzle.Bells(int(cfg.GetSequence().GetBells())))
}

// --- the cipher ---

// Cipher is the cipher: a ciphered message the players answer with the plain one.
type Cipher struct{}

// ID is PUZZLE_KIND_CIPHER.
func (Cipher) ID() playv1.PuzzleKind { return playv1.PuzzleKind_PUZZLE_KIND_CIPHER }

// Stored is "cipher".
func (Cipher) Stored() string { return "cipher" }

// Generates is false: the master writes the message and the key.
func (Cipher) Generates() bool { return false }

// Judges is true: a typed message can be wrong.
func (Cipher) Judges() bool { return true }

func cipherState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Cipher{Cipher: &playv1.CipherState{}}}
}

// CipherKey is the rules package's view of a solution's key.
func CipherKey(sol *playv1.CipherSolution) puzzle.CipherKey {
	return puzzle.CipherKey{Shift: int(sol.GetShift()), Keyword: sol.GetKeyword()}
}

// Build ciphers the master's message with their key: the config shows only the ciphertext.
func (Cipher) Build(in Input, _ int64) (Built, error) {
	cfg := in.Config.GetCipher()
	if cfg == nil {
		return Built{}, wrongKind("config")
	}
	sol := in.Solution.GetCipher()
	if sol == nil {
		return Built{}, refuse(playv1.PuzzleInvalidReason_PUZZLE_INVALID_REASON_KIND, "solution", "a cipher needs its message and key")
	}
	message := strings.TrimSpace(sol.GetMessage())
	ciphertext, err := puzzle.Encipher(message, CipherKey(sol))
	if err != nil {
		return Built{}, RulesError(err, "solution.cipher")
	}
	stored := &playv1.CipherSolution{Message: message}
	if sol.GetKeyword() != "" {
		stored.Method = &playv1.CipherSolution_Keyword{Keyword: strings.TrimSpace(sol.GetKeyword())}
	} else {
		stored.Method = &playv1.CipherSolution_Shift{Shift: sol.GetShift()}
	}
	return Built{
		Config:   &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Cipher{Cipher: &playv1.CipherConfig{Ciphertext: ciphertext, KeyClueId: cfg.GetKeyClueId()}}},
		Solution: &playv1.PuzzleSolution{Kind: &playv1.PuzzleSolution_Cipher{Cipher: stored}},
		Start:    cipherState(),
	}, nil
}

// Generate is always an error: a cipher has no generated start.
func (Cipher) Generate(Def, int64) (*playv1.PuzzleState, error) {
	return nil, errors.New("play: a cipher has no generated start")
}

// Move judges a typed message: the right one solves the cipher.
func (Cipher) Move(d Def, state *playv1.PuzzleState, mv *playv1.PuzzleMove) (Outcome, error) {
	if mv.GetCipher() == nil {
		return Outcome{}, wrongKind("move")
	}
	if state.GetCipher() == nil || d.Solution.GetCipher() == nil {
		return Outcome{}, wrongKind("state")
	}
	if err := typedText(mv.GetCipher().GetText(), "move.cipher.text"); err != nil {
		return Outcome{}, err
	}
	right := puzzle.Matches([]string{d.Solution.GetCipher().GetMessage()}, mv.GetCipher().GetText())
	return Outcome{State: state, Wrong: !right, Solved: right}, nil
}

// Solved is always false: see Riddle.Solved.
func (Cipher) Solved(_ Def, _ *playv1.PuzzleState) (bool, error) { return false, nil }

// Minimum is one move: the right message.
func (Cipher) Minimum(_ Def, _ *playv1.PuzzleState) (*playv1.PuzzleMinimum, error) {
	return &playv1.PuzzleMinimum{Solvable: true, Moves: 1}, nil
}

// PlayerConfig is the ciphered message and nothing else: which clue holds the key stays
// with the master (a player reads PuzzleRun.has_key_clue, and key_clue_id once found).
func (Cipher) PlayerConfig(cfg *playv1.PuzzleConfig) *playv1.PuzzleConfig {
	return &playv1.PuzzleConfig{Kind: &playv1.PuzzleConfig_Cipher{Cipher: &playv1.CipherConfig{Ciphertext: cfg.GetCipher().GetCiphertext()}}}
}

// Symbols is nil: the cipher has no faces.
func (Cipher) Symbols(*playv1.PuzzleConfig) []*playv1.PuzzleSymbol { return nil }
