package characters

import (
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

var damageFigureKindToProto = map[string]rulesv1.DamageFigureKind{
	rules.FigureTwoHands:          rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS,
	rules.FigureEnlarged:          rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_ENLARGED,
	rules.FigureSmallOrMediumForm: rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_SMALL_OR_MEDIUM_FORM,
	rules.FigureHalfHitPoints:     rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS,
	rules.FigureThrown:            rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN,
}

// fillCreatureFigures writes, for the master, the two damage figures on each action of a stat block whose text gives a
// second one (#1034), and says which actions' text says more than the app applies (#1637). An action whose damage was
// worked out to other dice for its owner has no figures.
func fillCreatureFigures(content *rules.Content, c *rulesv1.Creature) {
	for _, a := range c.GetActions() {
		plan, ok := content.MonsterActionPlan(a.GetKey())
		a.TextSaysMore = plan.Hit.More
		other := plan.Figures.Other
		if !ok || other == nil || len(a.GetDamage()) == 0 || a.GetDamage()[0].GetDice() != plan.Damage[0].DiceText {
			continue
		}
		a.Figures = []*rulesv1.DamageFigure{
			{Damage: plan.Damage[0].DiceText, DamageDice: diceToProto(plan.Damage[0].Dice)},
			{Kind: damageFigureKindToProto[other.Kind], Damage: other.DiceText, DamageDice: diceToProto(other.Dice)},
		}
	}
}
