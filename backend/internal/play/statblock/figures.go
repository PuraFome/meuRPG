package statblock

import (
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Figures writes on the attack lines of the master's turn options the damage figures of their actions (#1034) and
// whether their text says more than the app applies (#1637). p is
// the stat block of the combatant and sheet the attacks of its sheet; halfHP says its hit points are at or below half
// of the maximum, temporary ones left out; chosen the figures the master kept; targets the lists of the attacks, whose
// rows and distances past the melee reach are marked when the attack is a throw there with dice of its own. A line whose damage is no longer the stat block's gets
// nothing: the master changed it.
func Figures(opts *rulesv1.TurnOptions, targets []*playv1.AttackTargets, p *rules.MonsterPlan, sheet []link.Attack, st State) {
	for _, o := range opts.GetAttacks() {
		at := o.GetAttack()
		plan, ok := planOfLine(p, sheet, at.GetKey())
		if ok {
			at.TextSaysMore = plan.Hit.More
		}
		if ok && plan.Figures.Other != nil && hasDamageOf(at, plan.Damage[0]) {
			i := slices.IndexFunc(sheet, func(a link.Attack) bool { return a.Key == at.GetKey() })
			// A weapon that can be thrown and has a grip of two hands is thrown with the dice of one hand.
			grip := plan.Figures.Other.Kind == rules.FigureTwoHands && i >= 0 && canThrow(sheet[i])
			writeFigures(at, plan, st, grip)
			if i >= 0 && (grip || plan.Figures.Other.Kind == rules.FigureThrown) {
				markThrown(targets, sheet[i])
			}
		}
	}
}

// planOfLine finds the action of an attack line: by its key, or by the name of the sheet's attack of that key.
func planOfLine(p *rules.MonsterPlan, sheet []link.Attack, key string) (rules.ActionPlan, bool) {
	if strings.Contains(key, "#") {
		return p.Action(key)
	}
	i := slices.IndexFunc(sheet, func(a link.Attack) bool { return a.Key == key })
	if i < 0 {
		return rules.ActionPlan{}, false
	}
	plan, _, ok := ByCutName(p, sheet[i])
	return plan, ok
}

// hasDamageOf says the line rolls the dice and the type the stat block gives.
func hasDamageOf(at *rulesv1.Attack, d rules.ActionDamage) bool {
	dice := at.GetDamageDice()
	return at.GetDamageTypeKey() == d.TypeKey && int(dice.GetCount()) == d.Dice.Count &&
		int(dice.GetSides()) == d.Dice.Sides && int(dice.GetBonus()) == d.Dice.Bonus
}

var figureKinds = map[string]rulesv1.DamageFigureKind{
	rules.FigureTwoHands:          rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_TWO_HANDS,
	rules.FigureEnlarged:          rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_ENLARGED,
	rules.FigureSmallOrMediumForm: rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_SMALL_OR_MEDIUM_FORM,
	rules.FigureHalfHitPoints:     rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_HALF_HIT_POINTS,
	rules.FigureThrown:            rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN,
}

// besideFt is how far two creatures beside each other are.
const besideFt = 5

// canThrow says a melee attack has a range past its melee reach, at which it is a throw.
func canThrow(at link.Attack) bool { return AtRange(at, max(at.RangeFt, at.LongRangeFt)) }

// writeFigures writes the two figures of the action on the line: a swarm's is the app's pick and the others are the
// master's choice. The dice a throw rolls are written as the app's figure of kind thrown, in force for the targets
// markThrown marks: the thrown figure, or the first one of a weapon with a grip (grip).
func writeFigures(at *rulesv1.Attack, plan rules.ActionPlan, st State, grip bool) {
	other := plan.Figures.Other
	first := figure(rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_UNSPECIFIED, plan.Damage[0].DiceText, plan.Damage[0].Dice)
	second := figure(figureKinds[other.Kind], other.DiceText, other.Dice)
	at.FigureInForce = first
	switch other.Kind {
	case rules.FigureHalfHitPoints:
		at.AppFigure = first
		if st.HalfHP {
			at.AppFigure, at.FigureInForce = second, second
		}
	case rules.FigureThrown:
		at.AppFigure = second
	default:
		at.Figures = []*rulesv1.DamageFigure{first, second}
		if inForce(plan, st) {
			at.FigureInForce = second
		}
	}
	if grip {
		at.AppFigure = figure(rulesv1.DamageFigureKind_DAMAGE_FIGURE_KIND_THROWN, plan.Damage[0].DiceText, plan.Damage[0].Dice)
	}
}

func figure(kind rulesv1.DamageFigureKind, text string, d rules.DiceFormula) *rulesv1.DamageFigure {
	return &rulesv1.DamageFigure{Kind: kind, Damage: text, DamageDice: &rulesv1.DiceFormula{
		Count: conv.Int32(d.Count), Sides: conv.Int32(d.Sides), Bonus: conv.Int32(d.Bonus),
	}}
}

// markThrown marks, on the targets of the attack, the ones it is a throw for: on a map the ones past the melee reach;
// without one each distance a target may be at but beside, and the target when the distance taken with nothing said
// is one of those.
func markThrown(targets []*playv1.AttackTargets, at link.Attack) {
	if !canThrow(at) {
		return
	}
	for _, list := range targets {
		if list.GetAttackKey() != at.Key {
			continue
		}
		for _, t := range list.GetTargets() {
			t.ThrownFigure = t.DistanceFt != nil && AtRange(at, int(t.GetDistanceFt()))
			markDistances(t, at)
		}
	}
}

// markDistances marks the distances of a target without a map; there are none on one. With nothing said the attack
// is taken from beside when the two are beside or the attack reaches no farther than 5 ft, else at its range.
func markDistances(t *playv1.TargetInReach, at link.Attack) {
	if len(t.GetAtDistance()) == 0 {
		return
	}
	for _, e := range t.GetAtDistance() {
		e.ThrownFigure = e.GetDistance() != playv1.AttackDistance_ATTACK_DISTANCE_BESIDE
	}
	t.ThrownFigure = !t.GetBeside() && reach.AttackMelee(at) > besideFt
}
