// Package apiwords gives the API's names and the sentences of plain values.
package apiwords

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// Shape is the API's name of a grid shape.
func Shape(s grid.Shape) rulesv1.SpellAreaShape {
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

// CriticalRule is the rule a pending damage was made under: none for a hit
// that was not a critical one, otherwise the one the table had when it was opened
// (critical_max_rule: a critical hit with a flat damage keeps no maximum, and still
// reports it).
func CriticalRule(critical, maxRule bool) playv1.CriticalDamageRule {
	switch {
	case !critical:
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_UNSPECIFIED
	case maxRule:
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_MAX_PLUS_ROLL
	}
	return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_DOUBLED_DICE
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

// ReactionKinds are the API's names of the reaction windows' kinds.
var ReactionKinds = map[reaction.Kind]playv1.ReactionKind{
	reaction.Shield:              playv1.ReactionKind_REACTION_KIND_SHIELD,
	reaction.UncannyDodgeKind:    playv1.ReactionKind_REACTION_KIND_UNCANNY_DODGE,
	reaction.HellishRebukeKind:   playv1.ReactionKind_REACTION_KIND_HELLISH_REBUKE,
	reaction.CounterspellKind:    playv1.ReactionKind_REACTION_KIND_COUNTERSPELL,
	reaction.CuttingWords:        playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS,
	reaction.DeflectKind:         playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES,
	reaction.ManeuverReduceKind:  playv1.ReactionKind_REACTION_KIND_MANEUVER_REDUCE,
	reaction.ProtectionKind:      playv1.ReactionKind_REACTION_KIND_PROTECTION,
	reaction.FeatherFall:         playv1.ReactionKind_REACTION_KIND_FEATHER_FALL,
	reaction.SlowFall:            playv1.ReactionKind_REACTION_KIND_SLOW_FALL,
	reaction.Concentration:       playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE,
	reaction.MasterCheck:         playv1.ReactionKind_REACTION_KIND_MASTER_CHECK,
	reaction.Contest:             playv1.ReactionKind_REACTION_KIND_CONTEST,
	reaction.EffectSave:          playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE,
	reaction.LegendaryResistance: playv1.ReactionKind_REACTION_KIND_LEGENDARY_RESISTANCE,
	reaction.ParryKind:           playv1.ReactionKind_REACTION_KIND_PARRY,
	reaction.Dismount:            playv1.ReactionKind_REACTION_KIND_DISMOUNT,
	reaction.Readied:             playv1.ReactionKind_REACTION_KIND_READIED,
	reaction.Feature:             playv1.ReactionKind_REACTION_KIND_FEATURE,
}

// EffectKinds are the API's names of what a spell that reads hit points does.
var EffectKinds = map[string]playv1.SpellEffectKind{
	rules.SpellKindHPPool:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_POOL,
	rules.SpellKindHPThreshold: playv1.SpellEffectKind_SPELL_EFFECT_KIND_THRESHOLD,
	rules.SpellKindZeroHP:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_ZERO_HP,
	rules.SpellKindFlatHeal:    playv1.SpellEffectKind_SPELL_EFFECT_KIND_FLAT_HEAL,
	rules.SpellKindTempHP:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_TEMP_HP,
	rules.SpellKindMaxHP:       playv1.SpellEffectKind_SPELL_EFFECT_KIND_MAX_HP,
	rules.SpellKindRevive:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_REVIVE,
}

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
