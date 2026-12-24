package rules

import (
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/srd51"
)

// A damage bonus of a table creature goes into both figures of the text, with their averages: no line is at odds with the
// dice the attack rolls (#1034).
func TestApplyResolved_TheDamageTextHasTheDiceTheAttackRolls(t *testing.T) {
	t.Parallel()
	base := &srd51.Monster{Actions: []srd51.MonsterAction{{
		Name: "Longsword", HasAttack: true,
		Desc:   "Melee Weapon Attack: +3 to hit, reach 5 ft., one target. Hit: 5 (1d8 + 1) slashing damage, or 6 (1d10 + 1) slashing damage if used with two hands.",
		Damage: []srd51.MonsterDamage{{Dice: "1d8+1", DamageType: "damage-type:slashing"}},
	}, {
		Name: "Bite", HasAttack: true,
		Desc:   "Melee Weapon Attack: +0 to hit, reach 5 ft., one creature. Hit: 1 piercing damage.",
		Damage: []srd51.MonsterDamage{{Dice: "1", DamageType: "damage-type:piercing"}},
	}}}
	m, ok := ApplyResolved(base, ResolvedCreature{DamageBonus: 2})
	if !ok {
		t.Fatal("ApplyResolved() refused the block")
	}
	for i, want := range []string{
		"Hit: 7 (1d8 + 3) slashing damage, or 8 (1d10 + 3) slashing damage if used with two hands.",
		"Hit: 3 piercing damage.",
	} {
		if got := m.Actions[i].Desc; !strings.HasSuffix(got, want) {
			t.Errorf("%s = %q, want it to end %q", m.Actions[i].Name, got, want)
		}
	}
	if f := ReadAttackFigures(m.Actions[0].Desc); f.Other == nil || f.Other.DiceText != "1d10+3" {
		t.Errorf("the second figure reads back as %+v", f.Other)
	}
}
