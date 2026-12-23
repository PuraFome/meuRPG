// Package puzzlestate is the state and configuration of each kind of puzzle as the API says them, over plain values.
package puzzlestate

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// Ints are the numbers of a request or a configuration as Go ints.
func Ints(in []int32) []int {
	out := make([]int, len(in))
	for i, v := range in {
		out[i] = int(v)
	}
	return out
}

// SymbolsOf are the symbols of a puzzle as the API says them.
func SymbolsOf(in []puzzle.Symbol) []*playv1.PuzzleSymbol {
	out := make([]*playv1.PuzzleSymbol, len(in))
	for i, s := range in {
		out[i] = &playv1.PuzzleSymbol{Key: s.Key, NamePt: s.NamePT}
	}
	return out
}

// LightsSize is the side of the board of a lights puzzle.
func LightsSize(cfg *playv1.PuzzleConfig) int { return int(cfg.GetLights().GetSize()) }

// LightsState is the state of a board of n by n lights, from its bits.
func LightsState(n int, state uint64) *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Lights{Lights: &playv1.LightsState{Lit: puzzle.LightsToBools(n, state)}}}
}

// LockAlphabet is the alphabet of a lock's configuration, 0 when it names none.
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

// RiddleState is the state of a riddle, which holds nothing.
func RiddleState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Riddle{Riddle: &playv1.RiddleState{}}}
}

// CipherState is the state of a cipher, which holds nothing.
func CipherState() *playv1.PuzzleState {
	return &playv1.PuzzleState{Kind: &playv1.PuzzleState_Cipher{Cipher: &playv1.CipherState{}}}
}

// CipherKey is the rules package's view of a solution's key.
func CipherKey(sol *playv1.CipherSolution) puzzle.CipherKey {
	return puzzle.CipherKey{Shift: int(sol.GetShift()), Keyword: sol.GetKeyword()}
}
