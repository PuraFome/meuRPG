package apiwords

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// ModifierKindProto maps the kinds of modifier a card shows.
var ModifierKindProto = map[string]playv1.EffectModifierKind{
	rules.ModifierRollDie:           playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_ROLL_DIE,
	rules.ModifierACBonus:           playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_AC_BONUS,
	rules.ModifierSpeedMultiplier:   playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_SPEED_MULTIPLIER,
	rules.ModifierSaveAdvantage:     playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_SAVE_ADVANTAGE,
	rules.ModifierExtraAction:       playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_EXTRA_ACTION,
	rules.ModifierNoMove:            playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_NO_MOVE,
	rules.ModifierNoAction:          playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_NO_ACTION,
	rules.ModifierNoReaction:        playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_NO_REACTION,
	rules.ModifierRollBonus:         playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_ROLL_BONUS,
	rules.ModifierTempHP:            playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_TEMP_HP,
	rules.ModifierResistance:        playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_RESISTANCE,
	rules.ModifierAttackAdvantage:   playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_ATTACK_ADVANTAGE,
	rules.ModifierSaveDisadvantage:  playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_SAVE_DISADVANTAGE,
	rules.ModifierCheckDisadvantage: playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_CHECK_DISADVANTAGE,
	rules.ModifierWeaponHitDamage:   playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_WEAPON_HIT_DAMAGE,

	rules.ModifierAttackedDisadvantage: playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_ATTACKED_DISADVANTAGE,
	rules.ModifierDuplicates:           playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_DUPLICATES,
	rules.ModifierWeaponBonus:          playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_WEAPON_BONUS,
	rules.ModifierMinAC:                playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_MIN_AC,
	rules.ModifierClimbAsWalk:          playv1.EffectModifierKind_EFFECT_MODIFIER_KIND_CLIMB_AS_WALK,
}

// Modifier is one modifier of an effect as a card shows it.
func Modifier(m rules.EffectModifier) *playv1.EffectModifier {
	out := &playv1.EffectModifier{
		Kind: ModifierKindProto[m.Kind], Die: within(m.Die, 0, 100), Sign: within(m.Sign, -1, 1), Value: within(m.Value, -1000, 1000),
		Abilities: m.Abilities, AllowedActions: m.Allowed, MaxWeaponAttacks: within(m.MaxWeaponAttacks, 0, 10),
		ResistanceKind: m.ResistanceKind, DamageTypes: m.DamageTypes, WeaponKey: m.WeaponKey, WeaponNamePt: m.WeaponNamePT,
	}
	for _, a := range m.AppliesTo {
		if k, ok := RollKindProto[a]; ok {
			out.AppliesTo = append(out.AppliesTo, k)
		}
	}
	return out
}

// Card is a modifier of an effect's card, with the details of a weapon_hit_damage: what the caster's own card
// reads. The mark a marked_target leaves on its target carries no modifier, so no other player is ever given
// these numbers.
func Card(m rules.EffectModifier, names func(string) string) *playv1.EffectModifier {
	out := Modifier(m)
	if m.Kind != rules.ModifierWeaponHitDamage {
		return out
	}
	out.Hit = &playv1.WeaponHitDamage{
		Trigger: m.Trigger, Die: within(m.Die, 0, 100), Dice: within(m.Dice, 0, 100), PerSlotDice: within(m.PerSlotDice, 0, 100),
		MaxDice: within(m.MaxDice, 0, 100), DamageTypeKey: m.DamageType, Save: m.Save, ConditionKeys: m.OnFailConditions,
		ConditionDuration: m.ConditionDuration,
	}
	if m.DamageType != "" {
		out.Hit.DamageTypePt = names(m.DamageType)
	}
	for _, k := range m.OnFailConditions {
		out.Hit.ConditionNamesPt = append(out.Hit.ConditionNamesPt, names(k))
	}
	return out
}

// within is v held between low and high.
func within(v, low, high int) int32 {
	return conv.Int32(min(max(v, low), high))
}

// RollKindProto maps the rolls a modifier touches.
var RollKindProto = map[string]playv1.EffectRollKind{
	rules.RollAppliesAttack: playv1.EffectRollKind_EFFECT_ROLL_KIND_ATTACK,
	rules.RollAppliesSave:   playv1.EffectRollKind_EFFECT_ROLL_KIND_SAVE,
	rules.RollAppliesCheck:  playv1.EffectRollKind_EFFECT_ROLL_KIND_CHECK,
}

// ReactionKindProto are the reactions as the API names them.
var ReactionKindProto = map[reaction.Kind]playv1.ReactionKind{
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

// EffectChangeToProto are the changes of an effect's line, by the word its event keeps.
var EffectChangeToProto = map[string]playv1.CombatLogEffectChange{
	"added":      playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ADDED,
	"ended":      playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ENDED,
	"duration":   playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DURATION_CHANGED,
	"saved":      playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_SAVED,
	"failed":     playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_SAVE_FAILED,
	"damage":     playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE,
	"skipped":    playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_SAVE_SKIPPED,
	"temp_hp":    playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_TEMP_HP,
	"zone_moved": playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_ZONE_MOVED,
}

// EffectKindToProto are the kinds of hit point spell, by the word its event keeps.
var EffectKindToProto = map[string]playv1.SpellEffectKind{
	rules.SpellKindHPPool:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_POOL,
	rules.SpellKindHPThreshold: playv1.SpellEffectKind_SPELL_EFFECT_KIND_THRESHOLD,
	rules.SpellKindZeroHP:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_ZERO_HP,
	rules.SpellKindFlatHeal:    playv1.SpellEffectKind_SPELL_EFFECT_KIND_FLAT_HEAL,
	rules.SpellKindTempHP:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_TEMP_HP,
	rules.SpellKindMaxHP:       playv1.SpellEffectKind_SPELL_EFFECT_KIND_MAX_HP,
	rules.SpellKindRevive:      playv1.SpellEffectKind_SPELL_EFFECT_KIND_REVIVE,
}

// ActedForPlayerKinds are the lines of what a character does on its turn: when the master's hand
// made one for a player's character, the line says so (his corrections of hit points, conditions
// and the like are the master's own tools, not an act for the character).
var ActedForPlayerKinds = map[playv1.CombatLogKind]bool{
	playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK:                  true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_SPELL_CAST:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_DEATH_SAVE:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_MOVED:                   true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ACTION:                  true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_GEAR_SWAPPED:            true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ACTION_READIED:          true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ITEM_CHARGE_SPENT:       true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_ITEM_LAST_CHARGE_ROLLED: true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_AMMUNITION_SPENT:        true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_CONSUMABLE_USED:         true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_FEATURE_USED:            true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_RESOURCE:                true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_WILD_SHAPE:              true,
	playv1.CombatLogKind_COMBAT_LOG_KIND_TURN_PART_ENDED:         true,
}
