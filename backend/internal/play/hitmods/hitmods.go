// Package hitmods is the weapon hit damage modifier of an effect that lasts, over plain values.
package hitmods

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// HitModifierOf is the weapon_hit_damage modifier of an effect's modifiers.
func HitModifierOf(mods []rules.EffectModifier) (rules.EffectModifier, bool) {
	i := slices.IndexFunc(mods, func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierWeaponHitDamage })
	if i < 0 {
		return rules.EffectModifier{}, false
	}
	return mods[i], true
}

// HitDiceAt is the dice a weapon_hit_damage rolls when cast levelsAbove slot levels above the spell's own: Dice
// and PerSlotDice for each level, up to MaxDice when it has one.
func HitDiceAt(m rules.EffectModifier, levelsAbove int) int {
	n := m.Dice + m.PerSlotDice*max(levelsAbove, 0)
	if m.MaxDice > 0 {
		n = min(n, m.MaxDice)
	}
	return n
}

// WithoutHitModifiers is the modifiers that are not a weapon_hit_damage: what a spell with both kinds of block puts
// on its targets (the hit modifier is the caster's alone).
func WithoutHitModifiers(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(slices.Clone(mods), func(m rules.EffectModifier) bool { return m.Kind == rules.ModifierWeaponHitDamage })
}

// OnlyHitModifiers is the weapon_hit_damage modifiers: what the caster's own row carries.
func OnlyHitModifiers(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(slices.Clone(mods), func(m rules.EffectModifier) bool { return m.Kind != rules.ModifierWeaponHitDamage })
}
