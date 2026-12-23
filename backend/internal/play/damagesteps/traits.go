package damagesteps

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// TraitModifier is the modifier a sheet's resistance, immunity or vulnerability makes. A trait of the
// content that names no kind is a resistance.
func TraitModifier(r link.Resistance) combat.Modifier {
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

// JoinNote puts two notes of a part in one line.
func JoinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
