package reach

import (
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// ActionReachPT is a melee action's reach in meters, or a ranged action's range ("18 m / 72 m").
func ActionReachPT(a *rules.ActionAttack) string {
	if a.Melee {
		return Meters(conv.Int32(a.ReachFt))
	}
	text := Meters(conv.Int32(a.RangeFt))
	if a.LongRangeFt > 0 {
		text += " / " + Meters(conv.Int32(a.LongRangeFt))
	}
	return text
}
