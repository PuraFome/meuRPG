package damagesteps

import (
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// fireHitOn is what a hit of 10 fire damage lands on the sheet, through the resistances
// the content gives it and the damage step.
func fireHitOn(t *testing.T, srd *rules.Content, items []rules.SheetMagicItem) Landing {
	t.Helper()
	b := rules.Build{
		BaseScores: map[rules.Ability]int{rules.STR: 15, rules.DEX: 14, rules.CON: 13, rules.INT: 12, rules.WIS: 10, rules.CHA: 8},
		Race:       "race:human", Background: "background:acolyte",
		Classes:    []rules.ClassLevel{{Class: "class:fighter", Level: 1}},
		MagicItems: items,
	}
	var mods []combat.Modifier
	for _, r := range srd.Resistances(rules.Derive(b, srd)) {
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
		mods = append(mods, m)
	}
	return Settle(map[string]int{"damage-type:fire": 10}, mods, nil, combat.Origin{})
}

// An attuned Ring of Fire Resistance halves a fire hit in the damage step; the same ring listed
// unattuned does nothing.
func TestAttunedRingOfFireResistanceHalvesAFireHitAndAnUnattunedOneDoesNot(t *testing.T) {
	t.Parallel()
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("LoadSRD: %v", err)
	}
	const ring = "item:ring-of-resistance-fire"
	if got := fireHitOn(t, srd, []rules.SheetMagicItem{{Key: ring, Attuned: true}}).Amount; got != 5 {
		t.Errorf("attuned: the fire hit lands %d, want 5", got)
	}
	if got := fireHitOn(t, srd, []rules.SheetMagicItem{{Key: ring}}).Amount; got != 10 {
		t.Errorf("unattuned: the fire hit lands %d, want 10", got)
	}
}

// The settled fire step of the attuned ring names the item, by its Portuguese name, as its source.
func TestTheDamageStepOfTheAttunedFireRingNamesTheItem(t *testing.T) {
	t.Parallel()
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("LoadSRD: %v", err)
	}
	const ring = "item:ring-of-resistance-fire"
	name := srd.MagicItemNamePT(ring)
	if name == "" {
		t.Fatal("the ring has no Portuguese name")
	}
	land := fireHitOn(t, srd, []rules.SheetMagicItem{{Key: ring, Attuned: true}})
	steps := Proto(land.Groups, nil, srd.MagicItemNamePT, func(string) string { return "fogo" }, true)
	if len(steps) != 1 || !strings.Contains(steps[0].GetLabelPt(), "("+name+")") {
		t.Errorf("steps = %v, want one that names %q as its source", steps, name)
	}
}
