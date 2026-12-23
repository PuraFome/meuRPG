// Package critrule says the table's critical rule as the rules and the API read it.
package critrule

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// RuleOf is the rules engine's critical rule for the table's.
func RuleOf(r tablerules.Rules) combat.CriticalRule {
	if r.CriticalMaxPlusRoll {
		return combat.CriticalMaxPlusRoll
	}
	return combat.CriticalDoubledDice
}

// RuleProto is the table's critical rule as the API says it, for the
// screen's hint ("role os dados duas vezes" or "o máximo mais uma rolagem").
func RuleProto(r tablerules.Rules) playv1.CriticalDamageRule {
	if r.CriticalMaxPlusRoll {
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_MAX_PLUS_ROLL
	}
	return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_DOUBLED_DICE
}
