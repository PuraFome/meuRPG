package combat

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// cantripSheet is a sheet with two light weapons, Extra Attack and a cantrip made with the dagger.
func cantripSheet() (rules.Derived, rules.Attack, rules.Attack, rules.Attack) {
	dagger := rules.Attack{Key: "equipment:dagger", Kind: "weapon", Melee: true, Light: true}
	row := dagger
	row.Key, row.CastSpellKey, row.WeaponKey = "spell:x@mesa@equipment:dagger", "spell:x@mesa", dagger.Key
	sword := rules.Attack{Key: "equipment:shortsword", Kind: "weapon", Melee: true, Light: true}
	d := rules.Derived{
		AttacksPerAction: 2, Attacks: []rules.Attack{dagger, sword, row},
		Spells: []rules.CharacterSpell{{Spell: rules.SpellEntry{Key: "spell:x@mesa", CastingTime: rules.CastingTime{Amount: 1, Unit: rules.CastAction}}, Prepared: true}},
	}
	return d, dagger, sword, row
}

// optionOf is the attack option of the key.
func optionOf(t *testing.T, o TurnOptions, key string) AttackOption {
	t.Helper()
	for _, a := range o.Attacks {
		if a.Attack.Key == key {
			return a
		}
	}
	t.Fatalf("no option %s", key)
	return AttackOption{}
}

// A cantrip made with a weapon takes the whole action: before the attack it is offered beside the weapon, after it
// no attack of the Attack action is left, and it is never a bonus action attack.
func TestOptionsACantripMadeWithAWeaponSpendsTheAction(t *testing.T) {
	t.Parallel()
	d, dagger, sword, row := cantripSheet()
	before := Options(d, TurnState{}, Usage{})
	if !optionOf(t, before, row.Key).Enabled || len(before.Spells) != 0 {
		t.Errorf("before: row %+v, spells %+v, want the row enabled and no spell to cast", optionOf(t, before, row.Key), before.Spells)
	}
	cast := Options(d, TurnState{ActionUsed: true, AttacksMade: 1, LastAttackKey: row.Key}, Usage{})
	if cast.Economy.AttacksLeft != 0 || optionOf(t, cast, dagger.Key).Enabled || optionOf(t, cast, sword.Key).Enabled || optionOf(t, cast, row.Key).Enabled || optionOf(t, cast, sword.Key).Bonus != BonusNone {
		t.Errorf("after the cantrip: %+v, want nothing left and no bonus attack", cast.Attacks)
	}
	swung := Options(d, TurnState{ActionUsed: true, AttacksMade: 1, LastAttackKey: sword.Key}, Usage{})
	if got := optionOf(t, swung, row.Key); got.Enabled || got.Reason.Code != ReasonActionUsed || got.Bonus != BonusNone || !optionOf(t, swung, dagger.Key).Enabled {
		t.Errorf("after a sword attack: %+v, want the row disabled and Extra Attack left", got)
	}
}

// A second attack of Extra Attack leaves the row refused and no bonus attack for it, while the dagger has one.
func TestOptionsACantripMadeWithAWeaponIsNoBonusAttack(t *testing.T) {
	t.Parallel()
	d, dagger, sword, row := cantripSheet()
	spent := Options(d, TurnState{ActionUsed: true, AttacksMade: 2, LastAttackKey: sword.Key}, Usage{})
	if got := optionOf(t, spent, row.Key); got.Enabled || got.Bonus != BonusNone || optionOf(t, spent, dagger.Key).Bonus != BonusTwoWeapon {
		t.Errorf("after both attacks: row %+v, want no bonus attack for it (the dagger is one)", got)
	}
}

// One light weapon and the cantrip made with it are one light weapon: no off-hand attack.
func TestOptionsACantripMadeWithAWeaponIsNoSecondLightWeapon(t *testing.T) {
	t.Parallel()
	d, dagger, _, row := cantripSheet()
	d.AttacksPerAction, d.Attacks = 1, []rules.Attack{dagger, row}
	spent := Options(d, TurnState{ActionUsed: true, AttacksMade: 1, LastAttackKey: dagger.Key}, Usage{})
	if got := optionOf(t, spent, dagger.Key); got.Bonus != BonusNone || got.Enabled {
		t.Errorf("the dagger after its attack = %+v, want no off-hand attack", got)
	}
}
