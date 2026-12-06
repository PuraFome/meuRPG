package rules

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The reads of the sheet runner, taken on a build set up directly, answer what the engine's own tests assert.

// sheetValueOf reads the entry an expect selects from the snapshot of a build, as the sheet runner reads it.
func sheetValueOf(t *testing.T, b Build, e scenariotest.Expect) any {
	t.Helper()
	c := loadForTest(t)
	snap := shSnapshot(c, b, Derive(b, c), "")
	ids := shIDs(e, snap, snap)
	if len(ids) != 1 {
		t.Fatalf("read %s selects %v, want one entry", e.Read, ids)
	}
	return snap[ids[0]].Val
}

// TestSheetReadSpellcastingMatchesTestDerive: Pensantus, the wizard 3 of TestDerive, has a save DC of 14 and an attack bonus of 6.
func TestSheetReadSpellcastingMatchesTestDerive(t *testing.T) {
	t.Parallel()
	for which, want := range map[string]int{"save_dc": 14, "attack_bonus": 6} {
		e := scenariotest.Expect{Read: "spellcasting", Class: "class:wizard", Which: which}
		if got := sheetValueOf(t, pensantus(), e); got != want {
			t.Errorf("spellcasting %s = %v, want %d", which, got, want)
		}
	}
}

// TestSheetReadAmmunitionMatchesTheImprovisedMeleeLineTest: the shortbow of TestAnAmmunitionWeaponHasAnImprovisedMeleeLine fires equipment:arrow.
func TestSheetReadAmmunitionMatchesTheImprovisedMeleeLineTest(t *testing.T) {
	t.Parallel()
	b := standard("class:fighter", 5)
	b.BaseScores = map[Ability]int{STR: 14, DEX: 16, CON: 13, INT: 12, WIS: 10, CHA: 8}
	b.Weapons = []string{"equipment:shortbow", "equipment:handaxe", "equipment:longsword", "equipment:crossbow-light"}
	for key, want := range map[string]string{"equipment:shortbow": "equipment:arrow", "equipment:shortbow:melee": ""} {
		e := scenariotest.Expect{Read: "ammunition", Key: key}
		if got := sheetValueOf(t, b, e); got != want {
			t.Errorf("ammunition of %s = %q, want %q", key, got, want)
		}
	}
}
