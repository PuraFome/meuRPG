package statblock

import "github.com/PuraFome/meuRPG/backend/internal/rules"

// AfterHit says what a hit of the action offers once its damage landed: the card of its rider (a save asked of the
// target, or a condition the hit gives), or the reminder of what its text says after the hit (rules.HitText), and never
// both. A target the hit took down has no card, and the reminder comes in its place when the text says more.
func AfterHit(plan rules.ActionPlan, downed bool) (card, reminder bool) {
	if plan.Attack == nil {
		return false, false
	}
	card = !downed && ((plan.Save != nil && plan.Save.OnHit) || plan.HitCondition != nil)
	return card, !card && plan.Hit.After
}
