// Package legendary writes the numbers of the attacks a legendary creature's options make (RN-20, RN-29), in
// Portuguese, for the master's card. It reads a stat block's profile and plan and nothing of a session: package play asks
// it when it reads the stat blocks of a combat.
package legendary

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Details is, by option key, the numbers of the attack each "attack" option makes,
// in Portuguese: "Cauda: +14 · 2d8 + 8 de concussão · alcance 4,5 m". It is the master's
// (LegendaryOption.attack_detail_pt). An option of another kind, or whose action has no
// attack roll in the plan, has none.
func Details(p rules.LegendaryProfile, plan *rules.MonsterPlan) map[string]string {
	var out map[string]string
	for _, o := range p.Options {
		if o.Kind != "attack" || o.ActionKey == "" {
			continue
		}
		a, ok := plan.Action(o.ActionKey)
		if !ok || a.Attack == nil {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[o.Key] = attackDetailPT(a)
	}
	return out
}

// attackDetailPT is the line of an action with an attack roll: its name, attack bonus, damage and reach.
func attackDetailPT(a rules.ActionPlan) string {
	name := cmp.Or(a.NamePT, a.Name)
	parts := []string{fmt.Sprintf("%s: %+d", name, a.Attack.Bonus)}
	var dmg []string
	for _, d := range a.Damage {
		dmg = append(dmg, damageDiceText(d.Dice)+" de "+d.TypeNamePT)
	}
	if len(dmg) > 0 {
		parts = append(parts, strings.Join(dmg, " + "))
	}
	parts = append(parts, "alcance "+attackReachPT(a.Attack))
	return strings.Join(parts, " · ")
}

// damageDiceText writes a damage part's dice: "2d8 + 8", "1d6 - 1", or a flat "5".
func damageDiceText(d rules.DiceFormula) string {
	if d.Count == 0 {
		return strconv.Itoa(d.Bonus)
	}
	text := fmt.Sprintf("%dd%d", d.Count, d.Sides)
	switch {
	case d.Bonus > 0:
		text += fmt.Sprintf(" + %d", d.Bonus)
	case d.Bonus < 0:
		text += fmt.Sprintf(" - %d", -d.Bonus)
	}
	return text
}

// attackReachPT is a melee attack's reach in meters, or a ranged attack's range ("18 m / 72 m").
func attackReachPT(a *rules.ActionAttack) string {
	if a.Melee {
		return reach.Meters(conv.Int32(a.ReachFt))
	}
	text := reach.Meters(conv.Int32(a.RangeFt))
	if a.LongRangeFt > 0 {
		text += " / " + reach.Meters(conv.Int32(a.LongRangeFt))
	}
	return text
}
