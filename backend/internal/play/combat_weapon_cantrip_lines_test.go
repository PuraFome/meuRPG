package play

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// These tests need no database.

// One light weapon and the cantrip made with it are one light weapon.
func TestLightMeleeCountsNoCantripLine(t *testing.T) {
	t.Parallel()
	dagger := link.Attack{Key: "equipment:dagger", Melee: true, Light: true}
	row := dagger
	row.Key, row.CastSpellKey, row.WeaponKey = "spell:x@mesa@equipment:dagger", "spell:x@mesa", dagger.Key
	if got := lightMelee(link.Sheet{Attacks: []link.Attack{dagger, row}}); got != 1 {
		t.Errorf("light melee weapons = %d, want 1", got)
	}
}

// The reason of a disabled cantrip made with a weapon is written as an attack cantrip's is.
func TestSpellReasonsOfACantripMadeWithAWeapon(t *testing.T) {
	t.Parallel()
	o := &rulesv1.TurnOptions{Attacks: []*rulesv1.AttackOption{{
		Attack: &rulesv1.Attack{NamePt: "Lâmina de Brasa com Adaga", Kind: rulesv1.AttackKind_ATTACK_KIND_WEAPON, CastSpellKey: "spell:x@mesa"},
		Reason: &rulesv1.DisabledReason{Code: rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ARMOR_NOT_PROFICIENT},
	}}}
	explainSpellReasons(o)
	want := spellReasonSentence(rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ARMOR_NOT_PROFICIENT, "Lâmina de Brasa com Adaga", rulesv1.ActionEconomy_ACTION_ECONOMY_UNSPECIFIED)
	if got := o.GetAttacks()[0].GetReason().GetTextPt(); got != want {
		t.Errorf("reason = %q, want %q", got, want)
	}
}
