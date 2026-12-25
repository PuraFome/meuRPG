package statblock

import (
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/rulewarn"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The grapple of a hit over plain values (SRD 5.1, Monsters): who is too big for it, how many the attack holds at once,
// and the restraint that comes with the hold and leaves with it.

// The two conditions of a grapple.
const (
	CondGrappled   = "condition:grappled"
	CondRestrained = "condition:restrained"
)

// Hold is a grapple in force: who holds whom, and the action of the stat block that made it ("" for none).
type Hold struct{ Grappler, Grappled, Action string }

// TooBig says a creature of the size is bigger than the grapple takes.
func TooBig(h *rules.ActionHitCondition, size string) bool {
	return h != nil && h.MaxSize != "" && combat.SizeRank(strings.ToLower(size)) > combat.SizeRank(strings.ToLower(h.MaxSize))
}

// Full is who the grappler holds with the action, when one more would pass the limit: nil when the target may be taken,
// as a target the action holds already may. A limit of 0 is none.
func Full(holds []Hold, grappler, action string, limit int, target string) []string {
	var held []string
	for _, h := range holds {
		if h.Grappler != grappler || h.Action != action {
			continue
		}
		if h.Grappled == target {
			return nil
		}
		held = append(held, h.Grappled)
	}
	if limit == 0 || len(held) < limit {
		return nil
	}
	return held
}

// Held writes, on each attack of the lists whose grapple takes no other target, who the grappler holds with it. p is
// the grappler's stat block and sheet the attacks of its sheet, as in Figures.
func Held(targets []*playv1.AttackTargets, p *rules.MonsterPlan, sheet []link.Attack, holds []Hold, grappler string) {
	for _, list := range targets {
		if plan, ok := planOfLine(p, sheet, list.GetAttackKey()); ok && plan.HitCondition != nil {
			list.HeldIds = Full(holds, grappler, plan.Key, plan.HitCondition.MaxHeld, "")
		}
	}
}

// GripFull is the break of an attack whose grapple takes no other creature, nil when the target may be taken.
func GripFull(holds []Hold, p rules.ActionPlan, attacker, target string) *rulewarn.Break {
	if p.HitCondition == nil {
		return nil
	}
	held := Full(holds, attacker, p.Key, p.HitCondition.MaxHeld, target)
	if held == nil {
		return nil
	}
	return &rulewarn.Break{Rule: playv1.MasterRule_MASTER_RULE_ATTACK_ALREADY_HOLDS, Breaker: attacker, Target: target, Held: held}
}

// Restraint is what a creature's conditions are once a hold takes it, and whether the hold is what restrains it.
// effects are the conditions a lasting effect gives it, byHold says the hold it was in restrained it, and gives that
// the new one does. A restraint from before by another hand stays that hand's.
func Restraint(conditions, effects []string, byHold, gives bool) ([]string, bool) {
	out := slices.Clone(conditions)
	had := slices.Contains(out, CondRestrained)
	switch {
	case gives && !had:
		out = append(out, CondRestrained)
	case !gives && byHold && !slices.Contains(effects, CondRestrained):
		out = without(out, CondRestrained)
	}
	return out, gives && (!had || byHold || slices.Contains(effects, CondRestrained))
}

// LetGo is the conditions of a creature whose hold ended: it is grappled no more, and restrained no more when the hold
// restrained it, unless a lasting effect gives the condition.
func LetGo(conditions, effects []string, byHold bool) []string {
	out := slices.Clone(conditions)
	if !slices.Contains(effects, CondGrappled) {
		out = without(out, CondGrappled)
	}
	if byHold && !slices.Contains(effects, CondRestrained) {
		out = without(out, CondRestrained)
	}
	return out
}

func without(conditions []string, key string) []string {
	return slices.DeleteFunc(conditions, func(k string) bool { return k == key })
}
