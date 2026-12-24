package effectmods

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// MoveMark is the modifier of the mark a weapon attack cantrip leaves: the dice of the caster's level at the hit.
func MoveMark(d rules.CantripDice) rules.EffectModifier {
	return rules.EffectModifier{Kind: rules.ModifierOnMoveDamage, Dice: d.Count, Die: d.Sides, DamageType: d.DamageType}
}

// MoveMarkOf is the move mark among the modifiers.
func MoveMarkOf(mods []rules.EffectModifier) (rules.EffectModifier, bool) {
	i := slices.IndexFunc(mods, func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierOnMoveDamage })
	if i < 0 {
		return rules.EffectModifier{}, false
	}
	return mods[i], true
}
