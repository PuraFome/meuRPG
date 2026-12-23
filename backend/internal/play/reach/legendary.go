package reach

import "github.com/PuraFome/meuRPG/backend/internal/rules"

// LegendaryAttackDetails is, by option key, the numbers of the attack each "attack" option makes,
// in Portuguese: "Cauda: +14 · 2d8 + 8 de concussão · alcance 4,5 m". It is the master's
// (LegendaryOption.attack_detail_pt). An option of another kind, or whose action has no
// attack roll in the plan, has none.
func LegendaryAttackDetails(p rules.LegendaryProfile, plan *rules.MonsterPlan) map[string]string {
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
		out[o.Key] = AttackLine(a)
	}
	return out
}
