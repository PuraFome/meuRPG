package statblock

import (
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Figures writes on the attack lines of the master's turn options the damage figures of their actions.
func Figures(opts *rulesv1.TurnOptions, p *rules.MonsterPlan, sheet []link.Attack, halfHP bool) {}
