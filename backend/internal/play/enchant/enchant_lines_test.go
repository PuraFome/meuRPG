package enchant

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// The lines of a dagger, of the cantrip made with it and of another weapon. The names are invented.
func daggerLines() []link.Attack {
	dagger := link.Attack{Key: "equipment:dagger", Name: "Adaga", Weapon: true, Carried: true, Enchantable: true, ToHit: 5, DiceCount: 1, DiceSides: 4, DiceBonus: 3}
	row := dagger
	row.Key, row.CastSpellKey, row.WeaponKey = "spell:x@mesa@equipment:dagger", "spell:x@mesa", dagger.Key
	other := dagger
	other.Key, other.Name = "equipment:handaxe", "Machadinha"
	return []link.Attack{dagger, row, other}
}

// The bonus on a weapon goes to its own line and to the line of a cantrip made with it, once each.
func TestApplyPutsTheBonusOnTheLineOfACantripMadeWithTheWeapon(t *testing.T) {
	t.Parallel()
	got := Apply(daggerLines(), map[string]int{"equipment:dagger": 1})
	for i, want := range []int{1, 1, 0} {
		a := got[i]
		if a.ToHit != 5+want || a.DiceBonus != 3+want || a.Magical != (want > 0) {
			t.Errorf("%s: attack %+d, damage %+d, magical %v, want %+d, %+d and %v", a.Key, a.ToHit, a.DiceBonus, a.Magical, 5+want, 3+want, want > 0)
		}
	}
}

// The options of a turn say the same numbers as the lines.
func TestApplyOptionsPutsTheBonusOnTheLineOfACantripMadeWithTheWeapon(t *testing.T) {
	t.Parallel()
	option := func(key, weapon string) *rulesv1.AttackOption {
		return &rulesv1.AttackOption{Attack: &rulesv1.Attack{Key: key, WeaponKey: weapon, AttackBonus: 5, DamageDice: &rulesv1.DiceFormula{Count: 1, Sides: 4, Bonus: 3}, Damage: "1d4+3"}}
	}
	opts := &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{
		option("equipment:dagger", ""), option("spell:x@mesa@equipment:dagger", "equipment:dagger"), option("equipment:handaxe", ""),
	}}
	ApplyOptions(opts, map[string]int{"equipment:dagger": 1})
	for i, want := range []struct {
		bonus  int32
		damage string
	}{{6, "1d4+4"}, {6, "1d4+4"}, {5, "1d4+3"}} {
		a := opts.GetAttacks()[i].GetAttack()
		if a.GetAttackBonus() != want.bonus || a.GetDamage() != want.damage {
			t.Errorf("%s: attack %+d, damage %s, want %+d and %s", a.GetKey(), a.GetAttackBonus(), a.GetDamage(), want.bonus, want.damage)
		}
	}
}

// The spell is cast on a weapon: the line of a cantrip made with it is no weapon to pick.
func TestChoicesLeaveOutTheLinesOfCantrips(t *testing.T) {
	t.Parallel()
	var keys []string
	for _, c := range Choices(daggerLines(), nil) {
		keys = append(keys, c.GetKey())
	}
	if len(keys) != 2 || keys[0] != "equipment:dagger" || keys[1] != "equipment:handaxe" {
		t.Errorf("choices = %v, want the two weapons", keys)
	}
}
