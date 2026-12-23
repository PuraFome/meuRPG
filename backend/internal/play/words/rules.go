package words

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// CriticalRuleOf is the rules engine's critical rule for the table's.
func CriticalRuleOf(r tablerules.Rules) combat.CriticalRule {
	if r.CriticalMaxPlusRoll {
		return combat.CriticalMaxPlusRoll
	}
	return combat.CriticalDoubledDice
}

// CriticalRuleProto is the table's critical rule as the API says it, for the
// screen's hint ("role os dados duas vezes" or "o máximo mais uma rolagem").
func CriticalRuleProto(r tablerules.Rules) playv1.CriticalDamageRule {
	if r.CriticalMaxPlusRoll {
		return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_MAX_PLUS_ROLL
	}
	return playv1.CriticalDamageRule_CRITICAL_DAMAGE_RULE_DOUBLED_DICE
}

// SpellIgnoresCover is ignoresCover for a spell the caster casts: a ranged spell
// attack, when the caster's spell attacks ignore cover. A saving throw keeps the
// cover's bonus (Chama Sagrada's own rule aside).
func SpellIgnoresCover(t link.Traits, sp link.Spell) bool {
	return sp.AttackType == "ranged" && t.SpellAttackIgnoresCover
}

// ClearPartialCover takes half and three-quarters cover off a target list's entry: the
// attacker ignores it for this attack. Total cover stays.
func ClearPartialCover(t *playv1.TargetInReach) {
	if t.GetCover() == playv1.CoverDegree_COVER_DEGREE_HALF || t.GetCover() == playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS {
		t.Cover, t.CoverSource = playv1.CoverDegree_COVER_DEGREE_NONE, playv1.CoverSource_COVER_SOURCE_UNSPECIFIED
	}
}
