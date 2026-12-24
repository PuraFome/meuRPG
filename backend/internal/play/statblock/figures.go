package statblock

import (
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Figures writes on the attack lines of the master's turn options the damage figures of their actions (#1034). p is
// the stat block of the combatant and sheet the attacks of its sheet; halfHP says its hit points are at or below half
// of the maximum, temporary ones left out; chosen the figures the master kept; targets the lists of the attacks, whose
// rows past the melee reach are marked for a thrown figure. A line whose damage is no longer the stat block's gets
// nothing: the master changed it.
func Figures(opts *rulesv1.TurnOptions, targets []*playv1.AttackTargets, p *rules.MonsterPlan, sheet []link.Attack, st State) {
	for _, o := range opts.GetAttacks() {
		at := o.GetAttack()
		plan, ok := planOfLine(p, sheet, at.GetKey())
		if ok && plan.Figures.Other != nil && hasDamageOf(at, plan.Damage[0]) {
			writeFigures(at, plan, st)
			markThrown(targets, plan, sheet, at.GetKey())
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

// writeFigures writes the two figures of the action on the line: a swarm's is the app's pick, a throw's other figure is
// written as the app's too and is in force for the targets markThrown marks, and the others are the master's choice. The one in force is the choice kept, else the first listed.
func writeFigures(at *rulesv1.Attack, plan rules.ActionPlan, st State) {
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
}

func figure(kind rulesv1.DamageFigureKind, text string, d rules.DiceFormula) *rulesv1.DamageFigure {
	return &rulesv1.DamageFigure{Kind: kind, Damage: text, DamageDice: &rulesv1.DiceFormula{
		Count: conv.Int32(d.Count), Sides: conv.Int32(d.Sides), Bonus: conv.Int32(d.Bonus),
	}}
}

// markThrown marks, on the targets of the attack with the key, the ones the thrown figure is for: past the melee reach,
// which only a map tells.
func markThrown(targets []*playv1.AttackTargets, plan rules.ActionPlan, sheet []link.Attack, key string) {
	i := slices.IndexFunc(sheet, func(a link.Attack) bool { return a.Key == key })
	if i < 0 || plan.Figures.Other.Kind != rules.FigureThrown {
		return
	}
	for _, list := range targets {
		if list.GetAttackKey() != key {
			continue
		}
		for _, t := range list.GetTargets() {
			t.ThrownFigure = t.DistanceFt != nil && AtRange(sheet[i], int(t.GetDistanceFt()))
		}
	}
}
