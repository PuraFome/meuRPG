package effecttext

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

func PhaseProto(p string) playv1.EffectPhase {
	switch p {
	case combat.PhaseStart:
		return playv1.EffectPhase_EFFECT_PHASE_START
	case combat.PhaseEnd:
		return playv1.EffectPhase_EFFECT_PHASE_END
	}
	return playv1.EffectPhase_EFFECT_PHASE_UNSPECIFIED
}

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
}

// RollKindProto maps the rolls a modifier touches.
var RollKindProto = map[string]playv1.EffectRollKind{
	rules.RollAppliesAttack: playv1.EffectRollKind_EFFECT_ROLL_KIND_ATTACK,
	rules.RollAppliesSave:   playv1.EffectRollKind_EFFECT_ROLL_KIND_SAVE,
	rules.RollAppliesCheck:  playv1.EffectRollKind_EFFECT_ROLL_KIND_CHECK,
}

// EnhanceNotesPT are what an Aprimorar Habilidade gives besides the advantage, which the app does
// not count and the master narrates (SRD 5.1, Enhance Ability).
var EnhanceNotesPT = map[string]string{
	"con": "Resistência do Urso: 2d6 PV temporários, perdidos quando a magia acaba (o mestre concede).",
	"str": "Força do Touro: a capacidade de carga dobra.",
	"dex": "Graça do Gato: não sofre dano de queda de até 6 m se não estiver incapacitado.",
}
