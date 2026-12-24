package statblock

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// optionOf is the turn option of an attack with the key and the damage of the action of that key.
func optionOf(t *testing.T, c *rules.Content, key, action string) *rulesv1.AttackOption {
	t.Helper()
	plan, ok := c.MonsterActionPlan(action)
	if !ok {
		t.Fatalf("no action %s", action)
	}
	d := plan.Damage[0]
	return &rulesv1.AttackOption{Attack: &rulesv1.Attack{
		Key: key, DamageTypeKey: d.TypeKey,
		DamageDice: &rulesv1.DiceFormula{Count: int32(d.Dice.Count), Sides: int32(d.Dice.Sides), Bonus: int32(d.Dice.Bonus)},
	}}
}

func TestFigures(t *testing.T) {
	t.Parallel()
	c, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	const (
		longsword = "monster:hobgoblin#longsword"
		swarm     = "monster:swarm-of-rats#bites"
		javelin   = "monster:bugbear#javelin"
		two       = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS
		half      = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS
		first     = rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED
	)
	figuresOf := func(monster, key, action string, sheet []link.Attack, halfHP bool, edit func(*rulesv1.Attack)) *rulesv1.Attack {
		p, _ := c.MonsterPlan(monster)
		o := optionOf(t, c, key, action)
		if edit != nil {
			edit(o.Attack)
		}
		Figures(&rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{o}}, p, sheet, halfHP)
		return o.GetAttack()
	}

	at := figuresOf("monster:hobgoblin", longsword, longsword, nil, false, nil)
	if f := at.GetFigures(); len(f) != 2 || f[0].GetKind() != first || f[1].GetKind() != two || f[1].GetDamage() != "1d10+1" ||
		at.GetFigureInForce().GetDamage() != "1d8+1" || at.GetAppFigure() != nil {
		t.Errorf("a grip: %v", at)
	}
	// An attack of the sheet is found by its name.
	sheet := []link.Attack{{Key: "basic:0", Name: "Espada longa"}}
	p, _ := c.MonsterPlan("monster:hobgoblin")
	if a, ok := p.Action(longsword); ok {
		sheet[0].Name = a.NamePT
	}
	if at := figuresOf("monster:hobgoblin", "basic:0", longsword, sheet, false, nil); len(at.GetFigures()) != 2 {
		t.Errorf("a sheet's attack: %v", at)
	}
	// One the master changed has none.
	changed := figuresOf("monster:hobgoblin", longsword, longsword, nil, false, func(a *rulesv1.Attack) { a.DamageDice.Bonus = 4 })
	if len(changed.GetFigures()) != 0 || changed.GetFigureInForce() != nil || changed.GetAppFigure() != nil {
		t.Errorf("a changed attack: %v", changed)
	}
	for _, tc := range []struct {
		half bool
		kind rulesv1.DamageFigureKind
		dice string
	}{{false, first, "2d6"}, {true, half, "1d6"}} {
		at := figuresOf("monster:swarm-of-rats", swarm, swarm, nil, tc.half, nil)
		if len(at.GetFigures()) != 0 || at.GetAppFigure().GetKind() != tc.kind || at.GetAppFigure().GetDamage() != tc.dice || at.GetFigureInForce().GetDamage() != tc.dice {
			t.Errorf("a swarm, half %v: %v", tc.half, at)
		}
	}
	// A throw depends on the target.
	if at := figuresOf("monster:bugbear", javelin, javelin, nil, false, nil); len(at.GetFigures()) != 0 || at.GetAppFigure() != nil || at.GetFigureInForce().GetDamage() != "2d6+2" {
		t.Errorf("a throw: %v", at)
	}
}
