package spellreason

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The reason of a disabled cantrip made with a weapon is written as an attack cantrip's is.
func TestSpellReasonsOfACantripMadeWithAWeapon(t *testing.T) {
	t.Parallel()
	o := &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{{
		Attack: &rulesv1.Attack{NamePt: "Lâmina de Brasa com Adaga", Kind: rulesv1.AttackKind_ATTACK_KIND_WEAPON, CastSpellKey: "spell:x@mesa"},
		Reason: &rulesv1.DisabledReason{Code: rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ARMOR_NOT_PROFICIENT},
	}}}
	Explain(o)
	want := spellReasonSentence(rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ARMOR_NOT_PROFICIENT, "Lâmina de Brasa com Adaga", rulesv1.ActionEconomy_ACTION_ECONOMY_UNSPECIFIED)
	if got := o.GetAttacks()[0].GetReason().GetTextPt(); got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}
