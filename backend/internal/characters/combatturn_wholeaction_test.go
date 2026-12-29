package characters

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Only an attack added beside a creature's Multiattack says that it takes the whole action (#1914): not its base's
// attack, and not a cantrip, which takes the action too but is not told apart by this field.
func TestTheAttackOptionSaysWholeActionOnlyForAnAddedAttack(t *testing.T) {
	t.Parallel()
	out := turnOptionsToProto(combat.TurnOptions{Attacks: []combat.AttackOption{
		{Attack: rules.Attack{Key: "added", Kind: "weapon", Added: true}},
		{Attack: rules.Attack{Key: "base", Kind: "weapon"}},
		{Attack: rules.Attack{Key: "cantrip", Kind: "spell"}},
		{Attack: rules.Attack{Key: "blade", Kind: "weapon", CastSpellKey: "spell:blade"}},
	}})
	want := map[string]bool{"added": true, "base": false, "cantrip": false, "blade": false}
	for _, o := range out.GetAttacks() {
		if key := o.GetAttack().GetKey(); o.GetWholeAction() != want[key] {
			t.Errorf("%s: whole_action = %v, want %v", key, o.GetWholeAction(), want[key])
		}
	}
	if len(out.GetAttacks()) != len(want) {
		t.Errorf("attacks = %d, want %d", len(out.GetAttacks()), len(want))
	}
}

// A stat block's attack that takes the whole action stays one on a basic sheet, and the long range typed on the sheet is kept.
func TestASheetsStatBlockAttackKeepsTheWholeActionAndTheTypedLongRange(t *testing.T) {
	t.Parallel()
	creature := rules.Derived{Attacks: []rules.Attack{{NamePT: "Canhão", Added: true, BonusTrait: true, LongRangeFt: 320}}}
	attack := rules.Attack{Name: "Canhão", NamePT: "Canhão", Kind: "weapon", RangeFt: 80}
	shapeBasicAttack(&attack, creature, &charactersv1.BasicAttack{Name: "Canhão", RangeFt: 80, LongRangeFt: 200})
	if !attack.BonusTrait {
		t.Error("the bonus trait of the stat block's attack is lost on the sheet")
	}
	if !combatAttack(attack).Added || !attack.WholeAction() || attack.Melee || attack.LongRangeFt != 200 {
		t.Errorf("attack = %+v, want a ranged one of the whole action with a long range of 200", attack)
	}
}
