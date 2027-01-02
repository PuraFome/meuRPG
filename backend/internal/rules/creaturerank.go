package rules

import (
	"cmp"
	"slices"
	"strings"
)

// rankCreatures orders a name search in place and returns it: the names that
// equal the folded query, then the ones that begin with it, then the rest, each
// group keeping the Portuguese order. A blank query changes nothing.
func rankCreatures(list []CreatureEntry, query string) []CreatureEntry {
	const exact, begins, holds = 0, 1, 2
	rank := func(e CreatureEntry) int {
		pt, en := foldPT(e.NamePT), foldPT(e.Name)
		switch {
		case pt == query || en == query:
			return exact
		case strings.HasPrefix(pt, query) || strings.HasPrefix(en, query):
			return begins
		}
		return holds
	}
	slices.SortStableFunc(list, func(a, b CreatureEntry) int { return cmp.Compare(rank(a), rank(b)) })
	return list
}
