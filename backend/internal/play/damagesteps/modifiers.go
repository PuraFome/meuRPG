package damagesteps

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// SheetModifiers are the resistances, immunities, vulnerabilities and flat reductions a character's sheet gives.
// What holds only in a rage holds while the character rages and wears no heavy armor.
func SheetModifiers(t link.Traits, raging bool) []combat.Modifier {
	var out []combat.Modifier
	for _, r := range t.Resistances {
		if rules.ResistanceActive(r.While, raging && !t.HeavyArmor) {
			out = append(out, traitModifier(r))
		}
	}
	for _, r := range t.DamageReductions {
		m := combat.Modifier{Kind: combat.StepReduction, Source: r.Source, Amount: r.Amount}
		if r.Nonmagical {
			m.Qualifier = combat.QualifierNonmagical
		}
		out = append(out, m)
	}
	return out
}

// traitModifier is the modifier a sheet's resistance, immunity or vulnerability makes. A trait of the
// content that names no kind is a resistance.
func traitModifier(r link.Resistance) combat.Modifier {
	m := combat.Modifier{Kind: combat.StepResistance, Source: r.Source, DamageTypes: r.DamageTypes}
	switch r.Kind {
	case rules.ResistanceKindImmune:
		m.Kind = combat.StepImmunity
	case rules.ResistanceKindVulnerable:
		m.Kind = combat.StepVulnerability
	}
	if r.Nonmagical {
		m.Qualifier = combat.QualifierNonmagical
	}
	return m
}

// EffectModifiers are the modifiers one effect gives; an effect the master does not show makes hidden ones, and
// one for its owner alone, owner-only ones.
func EffectModifiers(source string, modifiers []rules.EffectModifier, shown, ownerOnly bool) []combat.Modifier {
	out := combat.EffectResistances(source, modifiers)
	for i := range out {
		out[i].Hidden, out[i].OwnerOnly = !shown, ownerOnly
	}
	return out
}

// Rebase is the stored steps of a damage of one type worked out from another amount before them, and what lands
// of it: for a reduction that comes before the resistance (Slow Fall).
func Rebase(groups []Group, before int32) ([]Group, int32) {
	if len(groups) == 1 && groups[0].Allot == nil {
		groups = []Group{groups[0]}
		groups[0].Before = before
	}
	return groups, Reapply(before, groups, nil)
}
