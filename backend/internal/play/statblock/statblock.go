// Package statblock finds the stat block action that an attack of an NPC's basic sheet was made from, over plain values.
package statblock

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// MaxAttackName is the longest attack name a basic sheet keeps (characters.maxAttackNameLength): the
// name of a sheet attack made from a stat block action is the action's, cut to it.
const MaxAttackName = 40

// ByCutName finds the attack action that a basic sheet's attack is made from: the one whose name, cut to
// the length a basic sheet keeps, is the attack's. When several share the cut name, the one whose numbers are
// the attack's. Actions the numbers do not tell apart match none (a limit or a rider is never taken from the
// wrong one), and ambiguous says that at least one of them is limited.
func ByCutName(p *rules.MonsterPlan, at link.Attack) (plan rules.ActionPlan, ambiguous, ok bool) {
	var found []rules.ActionPlan
	for _, a := range p.Actions {
		if a.Attack != nil && cutName(a.NamePT) == at.Name {
			found = append(found, a)
		}
	}
	if len(found) > 1 {
		found = slices.DeleteFunc(found, func(a rules.ActionPlan) bool { return !sameNumbers(a, at) })
		if len(found) > 1 {
			return rules.ActionPlan{}, slices.ContainsFunc(found, func(a rules.ActionPlan) bool { return a.Usage.Limited() }), false
		}
	}
	if len(found) != 1 {
		return rules.ActionPlan{}, false, false
	}
	return found[0], false, true
}

// sameNumbers says the sheet's attack has the numbers of the action: the attack bonus, the first damage part
// and the range as basicAttackOf writes them.
func sameNumbers(a rules.ActionPlan, at link.Attack) bool {
	if a.Attack == nil || len(a.Damage) == 0 {
		return false
	}
	d := a.Damage[0]
	return a.Attack.Bonus == at.ToHit && d.Dice.Count == at.DiceCount && d.Dice.Sides == at.DiceSides &&
		d.Dice.Bonus == at.DiceBonus && d.TypeKey == at.DamageType && sheetRangeOf(a.Attack) == at.RangeFt
}

// sheetRangeOf is the range a basic sheet writes for the attack: the range of a ranged or thrown attack, else
// the reach, and 0 for a melee attack at the normal reach.
func sheetRangeOf(a *rules.ActionAttack) int {
	reach := a.ReachFt
	if a.RangeFt > 0 {
		reach = a.RangeFt
	}
	if a.Melee && reach <= normalReachFt {
		return 0
	}
	return min(reach, maxPlanRangeFt)
}

// normalReachFt is the reach of a melee attack a basic sheet writes as range 0; maxPlanRangeFt the longest
// range it keeps (characters.maxRangeFt).
const (
	normalReachFt  = 5
	maxPlanRangeFt = 600
)

// cutName cuts an action's name to the length a basic sheet keeps.
func cutName(name string) string {
	if r := []rune(name); len(r) > MaxAttackName {
		return string(r[:MaxAttackName])
	}
	return name
}
