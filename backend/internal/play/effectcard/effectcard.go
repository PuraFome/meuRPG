// Package effectcard is what the card of a lasting effect reads of its modifiers: how the API spells them, the tags and the
// notes the table narrates.
package effectcard

import (
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/effecttext"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// PhaseProto is the API's phase of a turn an effect's saving throw is rolled at.
func PhaseProto(p string) playv1.EffectPhase {
	switch p {
	case combat.PhaseStart:
		return playv1.EffectPhase_EFFECT_PHASE_START
	case combat.PhaseEnd:
		return playv1.EffectPhase_EFFECT_PHASE_END
	}
	return playv1.EffectPhase_EFFECT_PHASE_UNSPECIFIED
}

// modifierKindProto maps the kinds of modifier a card shows.
var modifierKindProto = map[string]playv1.EffectModifierKind{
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

// rollKindProto maps the rolls a modifier touches.
var rollKindProto = map[string]playv1.EffectRollKind{
	rules.RollAppliesAttack: playv1.EffectRollKind_EFFECT_ROLL_KIND_ATTACK,
	rules.RollAppliesSave:   playv1.EffectRollKind_EFFECT_ROLL_KIND_SAVE,
	rules.RollAppliesCheck:  playv1.EffectRollKind_EFFECT_ROLL_KIND_CHECK,
}

// ModifierProto is one modifier of an effect as its card shows it, with the numbers held to the API's bounds.
func ModifierProto(m rules.EffectModifier) *playv1.EffectModifier {
	out := &playv1.EffectModifier{
		Kind: modifierKindProto[m.Kind], Die: conv.Int32(min(max(m.Die, 0), 100)), Sign: conv.Int32(min(max(m.Sign, -1), 1)), Value: conv.Int32(min(max(m.Value, -1000), 1000)),
		Abilities: m.Abilities, AllowedActions: m.Allowed, MaxWeaponAttacks: conv.Int32(min(max(m.MaxWeaponAttacks, 0), 10)),
		ResistanceKind: m.ResistanceKind, DamageTypes: m.DamageTypes,
	}
	for _, a := range m.AppliesTo {
		if k, ok := rollKindProto[a]; ok {
			out.AppliesTo = append(out.AppliesTo, k)
		}
	}
	return out
}

// ModifierTagsPT are the tags the modifiers of an effect add to the file's: the ability an
// Aprimorar Habilidade was cast for.
func ModifierTagsPT(key string, mods []rules.EffectModifier) []string {
	if isTableKey(key) {
		return nil // a table spell's tags already name the abilities (EffectTagsPT)
	}
	var out []string
	for _, m := range mods {
		if m.Kind != rules.ModifierCheckAdvantage {
			continue
		}
		for _, a := range m.Abilities {
			out = append(out, "Vantagem em testes de "+effecttext.AbilityPT[a])
		}
	}
	return out
}

// enhanceNotesPT are what an Aprimorar Habilidade gives besides the advantage, which the app does
// not count and the master narrates (SRD 5.1, Enhance Ability).
var enhanceNotesPT = map[string]string{
	"con": "Resistência do Urso: 2d6 PV temporários, perdidos quando a magia acaba (o mestre concede).",
	"str": "Força do Touro: a capacidade de carga dobra.",
	"dex": "Graça do Gato: não sofre dano de queda de até 6 m se não estiver incapacitado.",
}

// NarratedNotesPT are the lines of what the effect gives that the table plays by narration.
func NarratedNotesPT(key string, mods []rules.EffectModifier) []string {
	if isTableKey(key) {
		return nil // the notes are the SRD spell's own
	}
	var out []string
	for _, m := range mods {
		if m.Kind != rules.ModifierCheckAdvantage {
			continue
		}
		for _, a := range m.Abilities {
			if note := enhanceNotesPT[a]; note != "" {
				out = append(out, note)
			}
		}
	}
	return out
}

// isTableKey says the key is a spell, option or other entry the table wrote ("...@mesa").
func isTableKey(key string) bool { return strings.HasSuffix(key, "@mesa") }
