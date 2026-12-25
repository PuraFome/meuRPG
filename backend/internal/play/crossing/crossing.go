// Package crossing works out, over plain values, what of a change of a combat a player reads.
package crossing

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

// Pair is a creature inside an area.
type Pair[A, C any] struct {
	Area A
	In   C
}

// Pairs are the creatures of cs inside each of the areas, as in says.
func Pairs[A, C any](areas []A, cs []C, in func(A, C) bool) (out []Pair[A, C]) {
	for _, a := range areas {
		for _, c := range cs {
			if in(a, c) {
				out = append(out, Pair[A, C]{a, c})
			}
		}
	}
	return out
}

// Changed are the values that only one of was and is has, by key.
func Changed[T any, K comparable](was, is []T, key func(T) K) []T {
	only := func(a, b []T) []T {
		return slices.DeleteFunc(slices.Clone(a), func(v T) bool {
			return slices.ContainsFunc(b, func(o T) bool { return key(o) == key(v) })
		})
	}
	return append(only(was, is), only(is, was)...)
}

// Felt says an area changes what a creature inside it reads, whether or not its player sees the caster: the condition,
// the sight, the ground or the speed. listed is an area of a combat without a map, and spared a creature it lets be.
func Felt(d zonedef.Def, listed, spared bool) bool {
	return d.Silences || d.Sight != zonedef.SightNone || !listed && d.Difficult || listed && d.Slows && !spared
}
