package effecttext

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

// HitModifiersAtSlot is the modifiers with each weapon_hit_damage worked out for the slot: its Dice set to what the
// slot gives and its PerSlotDice zeroed, so the row says what to roll. The given modifiers are not changed.
func HitModifiersAtSlot(mods []rules.EffectModifier, levelsAbove int) []rules.EffectModifier {
	out := slices.Clone(mods)
	for i, m := range out {
		if m.Kind == rules.ModifierWeaponHitDamage {
			out[i].Dice, out[i].PerSlotDice = HitDiceAt(m, levelsAbove), 0
		}
	}
	return out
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

// TargetSideOf is the effect a spell with a weapon_hit_damage leaves on its targets: the effect without the hit
// modifier, nil when nothing else is left (a spell that only adds damage to the caster's hits).
func TargetSideOf(def *rules.EffectDef) *rules.EffectDef {
	rest := WithoutHitModifiers(def.Modifiers)
	if len(rest) == 0 && len(def.Conditions) == 0 {
		return nil
	}
	cast := *def
	cast.Modifiers, cast.TagsPT = rest, rules.EffectTagsPT(rest)
	return &cast
}

// TagsOfRow are the tags of the effect for one of its rows when the effect has a weapon_hit_damage: the caster's
// row reads the damage it adds to its hits, any other row what the spell does to its creature, never the damage.
func TagsOfRow(def *rules.EffectDef, mods []rules.EffectModifier) []string {
	if _, has := HitModifierOf(def.Modifiers); !has {
		return def.TagsPT
	}
	if _, ownsHit := HitModifierOf(mods); ownsHit {
		return rules.EffectTagsPT(OnlyHitModifiers(def.Modifiers))
	}
	return rules.EffectTagsPT(WithoutHitModifiers(def.Modifiers))
}
