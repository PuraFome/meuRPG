package combat

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// In a beast form the entry of a granted weapon cantrip says the form is the reason, not the class or the weapon.
func TestAGrantedWeaponCantripInBeastFormSaysTheFormIsTheReason(t *testing.T) {
	t.Parallel()
	d := rules.Derived{BeastForm: true, GrantedSpells: []rules.GrantedSpell{{
		Spell: rules.SpellEntry{Key: "spell:brasa@mesa", WeaponAttack: true}, AtWill: true,
	}}}
	got := Options(d, TurnState{}, Usage{}).Spells
	if len(got) != 1 || got[0].Enabled || got[0].Reason == nil || got[0].Reason.Code != ReasonBeastForm {
		t.Errorf("spells = %+v, want one off with the beast form's reason", got)
	}
}
