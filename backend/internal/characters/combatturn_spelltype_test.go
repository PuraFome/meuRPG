package characters

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestCombatAttackCarriesTheSpellAttackType(t *testing.T) {
	t.Parallel()
	got := combatAttack(rules.Attack{Kind: "spell", SpellAttackType: "melee", RangeFt: 30})
	if got.SpellAttackType != "melee" || got.Melee {
		t.Errorf("the line = %+v, want a melee spell attack that is no melee weapon", got)
	}
}
