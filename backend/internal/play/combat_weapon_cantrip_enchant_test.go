package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A cantrip made with an enchanted weapon takes the weapon's bonus on the attack and the damage (SRD 5.1, Magic
// Weapon), once, beside the +1 a table feature puts on the same weapon. These tests need the database.

func TestAWeaponCantripTakesTheBonusOfTheEnchantedWeaponOnce(t *testing.T) {
	t.Parallel()
	h := swordMage("equipment:dagger")
	h.enchanter = true
	h.traits = []*rulesv1.TableEffect{{Type: "weapon_rule", Weapon: "any", AttackBonus: 1, DamageBonus: 1, Line: "equipment:dagger"}}
	a := weaponCantripParty(t, h)
	// The sheet's line has the ability, the proficiency and the feature's +1.
	sheet := sheetLine(t, a.toren, emberDagger)
	if sheet.GetAttackBonus() != 7 || sheet.GetDamageDice().GetBonus() != 4 {
		t.Fatalf("fixture: the sheet's line attacks at %+d and damages with %+d, want +7 and +4", sheet.GetAttackBonus(), sheet.GetDamageDice().GetBonus())
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {2, 3}, "Brisa": {10, 3}},
	})
	e = a.passTo(t, e, "Pensantus")
	a.enchant(t, e, 2, "Toren", "equipment:dagger")
	e = a.passTo(t, e, "Toren")
	o := a.mustOptions(t, a.caio, e, "Toren")
	wantLine(t, "the cantrip's line", o, sheet, 1)
	wantLine(t, "the dagger's line", o, sheetLine(t, a.toren, "equipment:dagger"), 1)

	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(12))
	if d := hit.GetRoll().GetD20(); d.GetModifier() != 8 || d.GetTotal() != 20 {
		t.Errorf("attack roll = %v, want 12 + 8 = 20", hit.GetRoll())
	}
	got := a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), typedParts(
		&playv1.TypedPart{PartKey: partWeapon, Sum: 3}, &playv1.TypedPart{PartKey: emberKey, Sum: 8},
	)).GetPendingDamage()
	if got.GetAmount() != 16 {
		t.Errorf("amount = %d, want the typed 3 + 8 and the +5 of the line once = 16", got.GetAmount())
	}
}
