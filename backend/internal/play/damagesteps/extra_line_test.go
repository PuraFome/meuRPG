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

// A line its sheet's player may not read has no name: the refusal says only that it does not hold, and the weapon
// itself, thrown back by who caught it, holds.
func TestExtraRefusalOfAnUnreadLineNamesNothing(t *testing.T) {
	t.Parallel()
	x := link.ExtraDamage{Line: "weapon:lamina-secreta@mesa"}
	if got := ExtraRefusal(x, link.Attack{Key: "equipment:dagger", Weapon: true}, false, false); got != "Não vale para este ataque" {
		t.Errorf("on another line = %q", got)
	}
	if got := ExtraRefusal(x, link.Attack{Key: x.Line, Weapon: true}, true, false); got != "" {
		t.Errorf("on the weapon thrown back = %q, want none", got)
	}
}

// The master reads the name the refusal left out; a named line, or another refusal, gives nothing more.
func TestMasterRefusalNamesTheHiddenLine(t *testing.T) {
	t.Parallel()
	x := link.ExtraDamage{Line: "weapon:lamina-secreta@mesa", HiddenLineNamePT: "Lâmina Zyxw"}
	why := ExtraRefusal(x, link.Attack{Key: "equipment:dagger", Weapon: true}, false, false)
	if got := MasterRefusal(x, why); got != "Só vale com Lâmina Zyxw" {
		t.Errorf("master = %q", got)
	}
	if got := MasterRefusal(x, "Só vale com arma à distância"); got != "" {
		t.Errorf("another refusal = %q, want none", got)
	}
}
