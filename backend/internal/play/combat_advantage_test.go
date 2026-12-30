package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// TestShapeOfSpellReadsTheReachOfASelfSpell: Produce Flame's range is Self and its hurl reaches 30 ft, which is the
// range its attack roll is read at; an ordinary ranged spell keeps its range.
func TestShapeOfSpellReadsTheReachOfASelfSpell(t *testing.T) {
	t.Parallel()
	if got := shapeOfSpell(link.Spell{RangeKind: rules.RangeSelf, ReachFt: 30, AttackType: "ranged"}); got.RangeFt != 30 || got.Melee {
		t.Errorf("a Self spell with a 30 ft reach = %+v, want ranged at 30 ft", got)
	}
	if got := shapeOfSpell(link.Spell{RangeKind: rules.RangeRanged, RangeFt: 120, AttackType: "ranged"}); got.RangeFt != 120 {
		t.Errorf("a 120 ft spell = %+v, want 120 ft", got)
	}
}

// TestShapeOfAttackReadsTheSpellsOwnAttackType: a sheet's spell line is melee or ranged as its spell says, whatever
// its range; a line that does not say is read by the range.
func TestShapeOfAttackReadsTheSpellsOwnAttackType(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		line  link.Attack
		melee bool
	}{
		"melee with a longer reach": {link.Attack{Spell: true, SpellAttackType: "melee", RangeFt: 30}, true},
		"ranged at 5 ft":            {link.Attack{Spell: true, SpellAttackType: "ranged", RangeFt: 5}, false},
		"a stat block's melee line": {link.Attack{Spell: true, Melee: true, RangeFt: 10, ReachFt: 10}, true},
		"no type, touch":            {link.Attack{Spell: true, RangeFt: 5}, true},
		"no type, ranged":           {link.Attack{Spell: true, RangeFt: 120}, false},
	} {
		if got := shapeOfAttack(tc.line); got.Melee != tc.melee || got.Weapon {
			t.Errorf("%s: %+v, want melee = %v and no weapon", name, got, tc.melee)
		}
	}
}
