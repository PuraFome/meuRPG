// Package puzzlewire turns a puzzle of the rules into the messages of the API and back.
package puzzlewire

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// Ints are the numbers as ints.
func Ints(in []int32) []int {
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

// Symbols are the symbols of a puzzle as the API says them.
func Symbols(in []puzzle.Symbol) []*playv1.PuzzleSymbol {
	out := make([]*playv1.PuzzleSymbol, len(in))
	for i, s := range in {
		out[i] = &playv1.PuzzleSymbol{Key: s.Key, NamePt: s.NamePT}
	}
	return out
}

// LightsSize is the side of the grid of lights.
func LightsSize(cfg *playv1.PuzzleConfig) int { return int(cfg.GetLights().GetSize()) }

// LightsState is a lights puzzle's state.
func LightsState(n int, state uint64) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Lights{Lights: &playv1.LightsState{Lit: puzzle.LightsToBools(n, state)}}}
}

// LockAlphabet is the alphabet of a lock, 0 for none.
func LockAlphabet(cfg *playv1.PuzzleConfig) puzzle.Alphabet {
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

// RiddleState is a riddle's state.
func RiddleState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Riddle{Riddle: &playv1.RiddleState{}}}
}

// CipherState is a cipher's state.
func CipherState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Cipher{Cipher: &playv1.CipherState{}}}
}

// CipherKey is the rules package's view of a solution's key.
func CipherKey(sol *playv1.CipherSolution) puzzle.CipherKey {
	return puzzle.CipherKey{Shift: int(sol.GetShift()), Keyword: sol.GetKeyword()}
}
