package advantage

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// UnnamedBeside adds to what a player reads of a roll, in a combat without a map, the sources that rest
// on a creature standing beside which they do not see: they count, and are read as "Outra fonte" (RN-10).
// truth are the sources of the roll and seen those of what the player sees; hide is the hide so far.
func UnnamedBeside(truth, seen []combat.Source, hide func(combat.Source) bool) ([]combat.Source, func(combat.Source) bool) {
	var unseen []string
	out := slices.Clone(seen)
	for _, src := range truth {
		beside := src.Kind == combat.SourcePackTactics || src.Kind == combat.SourceHostileNearby
		if beside && !slices.ContainsFunc(seen, func(s combat.Source) bool { return s.Kind == src.Kind }) {
			unseen, out = append(unseen, src.Kind), append(out, src)
		}
	}
	return out, func(s combat.Source) bool { return slices.Contains(unseen, s.Kind) || hide != nil && hide(s) }
}
