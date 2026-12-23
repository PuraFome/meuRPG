package characters

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/damagesteps"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The extra damage of a line the players do not see, which the sheet has no attack with, stays in what the combat
// lists, without the line's name: its reason would name the weapon. A caught weapon thrown back is that line, so the
// extra applies to it.
func TestAnExtraDamageOfAHiddenWeaponNotInTheSheetKeepsNoName(t *testing.T) {
	t.Parallel()
	const key = "weapon:lamina-secreta@mesa"
	content, err := loadRules(t).With(rules.Overlay{Revision: 1, Weapons: []rules.TableWeapon{{
		TableEntry: rules.TableEntry{Key: key, NamePT: "Lâmina Secreta", Archived: true},
		Category:   "martial", Damage: "1d8", DamageType: "damage-type:slashing",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	extra := []rules.ExtraDamage{{Key: "feature:golpe@mesa", Line: key, LineNamePT: "Lâmina Secreta", Amount: 1}}
	only := func(d rules.Derived) link.ExtraDamage {
		t.Helper()
		got := traitsOf(content, d).ExtraDamages
		if len(got) != 1 {
			t.Fatalf("extra damages %+v, want the one", got)
		}
		return got[0]
	}
	x := only(rules.Derived{ExtraDamages: slices.Clone(extra)})
	if x.LineNamePT != "" {
		t.Errorf("without the weapon: line named %q, want no name", x.LineNamePT)
	}
	if why := damagesteps.ExtraRefusal(x, link.Attack{Key: "weapon:dagger", Weapon: true}, false, false); why != "Não vale para este ataque" {
		t.Errorf("another line: reason %q", why)
	}
	if why := damagesteps.ExtraRefusal(x, link.Attack{Key: key, Weapon: true}, true, false); why != "" {
		t.Errorf("the caught weapon thrown back: reason %q, want none", why)
	}
	held := rules.Derived{ExtraDamages: slices.Clone(extra), Attacks: []rules.Attack{{Key: key, Kind: "weapon"}}}
	if got := only(held).LineNamePT; got != "Lâmina Secreta" {
		t.Errorf("with the weapon: line named %q", got)
	}
}
