// Package crossing works out, over plain values, what of a change of a combat a player reads.
package crossing

import (
	"slices"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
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

// Reading is what those who see a creature read of it, the labels of its effects apart, as one value that compares.
type Reading string

// ReadingOf is the reading of p, the copy of a creature that who sees it receives. Nobody else reads a hidden one, so its
// reading says only that it is there.
func ReadingOf(p *playv1.Combatant, hidden bool) Reading {
	if hidden {
		p = &playv1.Combatant{Id: p.GetId()}
	}
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(p)
	if err != nil { // only a string that is not UTF-8
		return Reading(p.String())
	}
	return Reading(b)
}

// Differing are the creatures, each as it stood on its own side, that one side alone has, or that wasAs and isAs read
// differently, the one whose id is skip apart.
func Differing[C any](was, is []C, id func(C) string, skip string, wasAs, isAs func(C) Reading) []C {
	type seen struct {
		c   C
		key [2]string
	}
	read := func(cs []C, as func(C) Reading) (out []seen) {
		for _, c := range cs {
			if id(c) != skip {
				out = append(out, seen{c, [2]string{id(c), string(as(c))}})
			}
		}
		return out
	}
	var out []C
	for _, s := range Changed(read(was, wasAs), read(is, isAs), func(s seen) [2]string { return s.key }) {
		out = append(out, s.c)
	}
	return out
}
