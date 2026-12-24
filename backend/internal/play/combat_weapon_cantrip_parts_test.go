package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The parts of the hit of a cantrip made with a weapon, and CastSpell's answer to its spell. These tests
// need no database. The names are invented.

// cantripHit is a hit of a player's character with the dagger's cantrip row, adding dice d8 of thunder
// (none: the level adds nothing yet).
func cantripHit(dice int) hitFacts {
	row := link.Attack{
		Key: emberKey + "@equipment:dagger", Name: "Lâmina de Brasa com Adaga", Weapon: true, Melee: true, Finesse: true, Ability: "str",
		DiceCount: 1, DiceSides: 4, DamageType: "damage-type:piercing", CastSpellKey: emberKey, WeaponKey: "equipment:dagger",
	}
	if dice > 0 {
		row.CantripAdds = &rules.CantripAdds{Hit: &rules.CantripDice{Count: dice, Sides: 8, DamageType: "damage-type:thunder"}}
	}
	return hitFacts{
		attacker: playdb.Combatant{ID: "a", Kind: kindPlayer, Size: "medium", FeatureState: []byte(`{}`)},
		target:   playdb.Combatant{ID: "t", Size: "medium"},
		attack:   row,
		enc:      playdb.Encounter{Round: 1},
		names:    func(string) string { return "Lâmina de Brasa" },
	}
}

func TestTheHitOfAWeaponCantripHasItsSpellsPart(t *testing.T) {
	t.Parallel()
	for _, dice := range []int32{1, 2} {
		parts := cantripHit(int(dice)).buildParts()
		if len(parts) != 2 || parts[0].Key != partWeapon || parts[0].Plain {
			t.Fatalf("%d dice: parts = %+v, want the weapon and the spell's part", dice, parts)
		}
		p := parts[1]
		if p.Key != emberKey || p.Source != emberKey || p.Kind != partAuto || p.Choosable || p.Label != "Lâmina de Brasa" ||
			p.Count != dice || p.Sides != 8 || p.DamageType != "damage-type:thunder" {
			t.Errorf("part = %+v, want %dd8 of thunder added by itself", p, dice)
		}
		wantCriticalDice(t, p, int(dice))
	}
	if parts := cantripHit(0).buildParts(); parts != nil {
		t.Errorf("no dice at this level: parts = %+v, want none", parts)
	}
}

// wantCriticalDice checks the d8 part under each of the table's critical rules.
func wantCriticalDice(t *testing.T, p partRecord, dice int) {
	t.Helper()
	for rule, want := range map[combat.CriticalRule][2]int{combat.CriticalDoubledDice: {2 * dice, 0}, combat.CriticalMaxPlusRoll: {dice, 8 * dice}} {
		if count, fixed := partCriticalDice(p, true, rule); count != want[0] || fixed != want[1] {
			t.Errorf("critical dice under %v = %d and %d fixed, want %v", rule, count, fixed, want)
		}
	}
}

// A table feature's extra damage whose line is the dagger goes with the cantrip made with the dagger.
func TestExtraDamageOfTheDaggerGoesWithItsCantrip(t *testing.T) {
	t.Parallel()
	for line, want := range map[string]bool{"equipment:dagger": true, "equipment:longsword": false} {
		h := cantripHit(1)
		x := giantTrait(rules.ExtraDamageAnyTarget, "")
		x.Line, x.LineNamePT = line, "Arma"
		h.sheet.Traits.ExtraDamages = []link.ExtraDamage{x}
		p, ok := partByKey(h.extraDamageParts(), giantFeature)
		if !ok || p.Available != want {
			t.Errorf("line %s: part = %+v, want available %v", line, p, want)
		}
	}
}

// CastSpell of the spell of a cantrip that has attack rows answers as it answers an attack cantrip.
func TestCastSpellOfAWeaponCantripSaysToRollTheAttack(t *testing.T) {
	t.Parallel()
	opts := &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{{
		Enabled: true,
		Attack:  &rulesv1.Attack{Key: emberKey + "@equipment:dagger", Kind: rulesv1.AttackKind_ATTACK_KIND_WEAPON, CastSpellKey: emberKey},
	}}}
	for _, grantedBy := range []string{"", "trait:high-elf-cantrip"} {
		_, err := castableOf(opts, emberKey, grantedBy)
		if connect.CodeOf(err) != connect.CodeInvalidArgument || !strings.Contains(err.Error(), "use RollAttack") {
			t.Errorf("castableOf() granted by %q: error = %v, want invalid_argument: use RollAttack", grantedBy, err)
		}
	}
}
