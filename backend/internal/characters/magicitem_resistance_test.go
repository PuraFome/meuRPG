package characters

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/damagesteps"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// fireHitOn is what a hit of 10 fire damage lands on the sheet, through the resistances
// play reads of it and the damage step.
func fireHitOn(t *testing.T, srd *rules.Content, items []rules.SheetMagicItem) int32 {
	t.Helper()
	b := rules.Build{
		BaseScores: map[rules.Ability]int{rules.STR: 15, rules.DEX: 14, rules.CON: 13, rules.INT: 12, rules.WIS: 10, rules.CHA: 8},
		Race:       "race:human", Background: "background:acolyte",
		Classes:    []rules.ClassLevel{{Class: "class:fighter", Level: 1}},
		MagicItems: items,
	}
	resistances, _ := protections(srd, rules.Derive(b, srd))
	var mods []combat.Modifier
	for _, r := range resistances {
		mods = append(mods, combat.Modifier{Kind: combat.StepResistance, Source: r.Source, DamageTypes: r.DamageTypes})
	}
	return damagesteps.Settle(map[string]int{"damage-type:fire": 10}, mods, nil, combat.Origin{}).Amount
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
	if got := fireHitOn(t, srd, []rules.SheetMagicItem{{Key: ring, Attuned: true}}); got != 5 {
		t.Errorf("attuned: the fire hit lands %d, want 5", got)
	}
	if got := fireHitOn(t, srd, []rules.SheetMagicItem{{Key: ring}}); got != 10 {
		t.Errorf("unattuned: the fire hit lands %d, want 10", got)
	}
}
