package damagesteps

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// An extra damage of one weapon's line holds on the cantrip made with that weapon, and on no other weapon's.
func TestExtraRefusalTakesTheCantripMadeWithTheLinesWeapon(t *testing.T) {
	t.Parallel()
	x := link.ExtraDamage{Line: "equipment:dagger", LineNamePT: "Adaga"}
	row := func(weapon string) link.Attack {
		return link.Attack{Key: "spell:x@mesa@" + weapon, CastSpellKey: "spell:x@mesa", WeaponKey: weapon}
	}
	if got := ExtraRefusal(x, row("equipment:dagger"), false, false); got != "" {
		t.Errorf("on the dagger's row = %q, want none", got)
	}
	if got := ExtraRefusal(x, row("equipment:longsword"), false, false); got != "Só vale com Adaga" {
		t.Errorf("on the longsword's row = %q, want the refusal", got)
	}
}
