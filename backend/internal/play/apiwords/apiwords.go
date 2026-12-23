// Package apiwords says in the API's values what the server keeps or computes as its own words: covers, surfaces, area
// shapes, the critical rule, the TV's state word, the puzzles' alphabets and solve line, and a turn's sunlight trait, effect phase, move refusal and spell reason.
package apiwords

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/puzzle"
)

// CoverDegree is a cover as the API says it: NONE when there is none.
func CoverDegree(key string) playv1.CoverDegree {
	switch key {
	case "half":
		return playv1.CoverDegree_COVER_DEGREE_HALF
	case "three_quarters":
		return playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS
	case "total":
		return playv1.CoverDegree_COVER_DEGREE_TOTAL
	}
	return playv1.CoverDegree_COVER_DEGREE_NONE
}

// CoverSource is a cover's source as the API says it: UNSPECIFIED for none.
func CoverSource(key string) playv1.CoverSource {
	switch key {
	case "map":
		return playv1.CoverSource_COVER_SOURCE_MAP
	case "mark":
		return playv1.CoverSource_COVER_SOURCE_MARK
	}
	return playv1.CoverSource_COVER_SOURCE_UNSPECIFIED
}

// CoverMarkKey is a cover as the table stores the master's mark, and false for
// UNSPECIFIED (not a cover).
func CoverMarkKey(c playv1.CoverDegree) (string, bool) {
	switch c {
	case playv1.CoverDegree_COVER_DEGREE_NONE:
		return "none", true
	case playv1.CoverDegree_COVER_DEGREE_HALF:
		return "half", true
	case playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS:
		return "three_quarters", true
	case playv1.CoverDegree_COVER_DEGREE_TOTAL:
		return "total", true
	}
	return "", false
}

// SurfaceExtra is the word of a line's swim or climb extra.
func SurfaceExtra(s grid.Surface) playv1.SurfaceExtra {
	switch s {
	case grid.SurfaceWater:
		return playv1.SurfaceExtra_SURFACE_EXTRA_SWIM
	case grid.SurfaceClimb:
		return playv1.SurfaceExtra_SURFACE_EXTRA_CLIMB
	}
	return playv1.SurfaceExtra_SURFACE_EXTRA_UNSPECIFIED
}

// AreaShape is the API's name of a grid shape.
func AreaShape(s grid.Shape) rulesv1.SpellAreaShape {
	switch s {
	case grid.ShapeCone:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CONE
	case grid.ShapeCube:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CUBE
	case grid.ShapeCylinder:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_CYLINDER
	case grid.ShapeLine:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_LINE
	case grid.ShapeSphere:
		return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_SPHERE
	}
	return rulesv1.SpellAreaShape_SPELL_AREA_SHAPE_UNSPECIFIED
}

// TableCriticalRule is the table's critical rule as the API says it, for the
// screen's hint ("role os dados duas vezes" or "o máximo mais uma rolagem").
func TableCriticalRule(r tablerules.Rules) playv1.CriticalDamageRule {
	if r.CriticalMaxPlusRoll {
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_MAX_PLUS_ROLL
	}
	return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_DOUBLED_DICE
}

// PendingCriticalRule is the rule a pending damage was made under: none for a hit
// that was not a critical one, otherwise the one the table had when it was opened
// (critical_max_rule: a critical hit with a flat damage keeps no maximum, and still
// reports it).
func PendingCriticalRule(critical, maxRule bool) playv1.CriticalDamageRule {
	switch {
	case !critical:
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_UNSPECIFIED
	case maxRule:
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_MAX_PLUS_ROLL
	}
	return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_DOUBLED_DICE
}

// TVState is the word a player reads of a combatant (RN-20). A player character has a word only when it is
// down, stable or dead; an up one has none, as in the player's own read.
func TVState(state playv1.CombatantState) playv1.TvState {
	switch state {
	case playv1.CombatantState_COMBATANT_STATE_UNHURT:
		return playv1.TvState_TV_STATE_UNHURT
	case playv1.CombatantState_COMBATANT_STATE_HURT:
		return playv1.TvState_TV_STATE_HURT
	case playv1.CombatantState_COMBATANT_STATE_BADLY_HURT:
		return playv1.TvState_TV_STATE_VERY_HURT
	case playv1.CombatantState_COMBATANT_STATE_DEFEATED, playv1.CombatantState_COMBATANT_STATE_DEAD:
		return playv1.TvState_TV_STATE_DEFEATED
	case playv1.CombatantState_COMBATANT_STATE_DOWN, playv1.CombatantState_COMBATANT_STATE_STABLE:
		return playv1.TvState_TV_STATE_FALLEN
	}
	return playv1.TvState_TV_STATE_UNSPECIFIED
}

// SolveLine is what the players read once the puzzle is solved: the master's own
// text, or a generic line for what the action did, and nothing when it did nothing.
func SolveLine(master string, outcome playv1.PuzzleSolveOutcome, pointName string) string {
	if master != "" {
		return master
	}
	switch outcome {
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_DOOR_OPENED:
		return "Uma porta se abriu."
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_POINT_REVEALED:
		if pointName == "" { // the players do not see the point: its name is not theirs to read
			return "Algo apareceu no mapa."
		}
		return pointName + " apareceu no mapa."
	case playv1.PuzzleSolveOutcome_PUZZLE_SOLVE_OUTCOME_CLUE_REVEALED:
		return "Você ganhou uma pista." // the clue itself goes to the solver only
	}
	return ""
}

// LockAlphabet is the alphabet of a lock puzzle's configuration, 0 for none.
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

// PuzzleSymbols are a puzzle's symbols as the API says them.
func PuzzleSymbols(in []puzzle.Symbol) []*playv1.PuzzleSymbol {
	out := make([]*playv1.PuzzleSymbol, len(in))
	for i, s := range in {
		out[i] = &playv1.PuzzleSymbol{Key: s.Key, NamePt: s.NamePT}
	}
	return out
}
