package statblock

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The second figure of a table creature takes the damage bonus its first one got (#1034): both are dice of the same
// hit, on the plan and on the master's options.
func TestFigures_ATableCreaturesBonusIsOnBoth(t *testing.T) {
	t.Parallel()
	const key = "creature:capitao-duro@mesa"
	cases := []struct {
		base, action, first, second string
	}{
		{"monster:hobgoblin", "longsword", "1d8+3", "1d10+3"},
		{"monster:duergar", "war-pick", "1d8+4", "2d8+4"},
		{"monster:swarm-of-rats", "bites", "2d6+2", "1d6+2"},
	}
	for _, tc := range cases {
		c, err := srd(t).With(rules.Overlay{Revision: 1, Creatures: []rules.TableCreature{{
			TableEntry: rules.TableEntry{Key: key, NamePT: "Capitão Duro"}, BaseKey: tc.base, DamageBonus: 2,
		}}})
		if err != nil {
			t.Fatalf("%s: With() error = %v", tc.base, err)
		}
		action := key + "#" + tc.action
		plan, ok := c.MonsterActionPlan(action)
		if !ok || plan.Figures.Other == nil {
			t.Fatalf("%s: no figure on %s", tc.base, action)
		}
		if plan.Damage[0].DiceText != tc.first || plan.Figures.Other.DiceText != tc.second {
			t.Errorf("%s: plan = %s or %s, want %s or %s", tc.base, plan.Damage[0].DiceText, plan.Figures.Other.DiceText, tc.first, tc.second)
		}
		p, ok := c.MonsterPlan(key)
		if !ok {
			t.Fatalf("%s: no plan", tc.base)
		}
		o := optionOf(t, c, action, action)
		Figures(&rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{o}}, nil, p, nil, State{HalfHP: true})
		at := o.GetAttack()
		got := at.GetAppFigure()
		if len(at.GetFigures()) == 2 {
			got = at.GetFigures()[1]
		}
		if got.GetDamage() != tc.second {
			t.Errorf("%s: the master's second figure = %v, want %s", tc.base, got, tc.second)
		}
	}
}
