package statblock

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// ActionTargets lists, for each usable action of the stat block that picks its targets within a distance, who in lists
// for it; helps says the action has no attack, saving throw or damage. Total cover stops an attack and a spell (SRD 5.1,
// Cover) and no action of a stat block: the cover is told, and the target can be picked.
func ActionTargets(p *rules.MonsterPlan, usable func(rules.ActionPlan) bool, in func(rangeFt int32, helps bool) []*playv1.TargetInReach) []*playv1.CreatureActionTargets {
	var out []*playv1.CreatureActionTargets
	for _, a := range p.Actions {
		if a.RangeFt <= 0 || !usable(a) {
			continue
		}
		helps := a.Attack == nil && a.Save == nil && len(a.Damage) == 0
		targets := in(int32(min(a.RangeFt, maxPlanRangeFt)), helps)
		for _, t := range targets {
			t.Untargetable = false
		}
		out = append(out, &playv1.CreatureActionTargets{ActionKey: a.Key, Targets: targets})
	}
	return out
}
