package characters

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The extra damage of a line the players do not see, which the sheet has no attack with, is not among what the
// combat lists: its reason would name the weapon.
func TestAnExtraDamageOfAHiddenWeaponNotInTheSheetIsLeftOut(t *testing.T) {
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
	lines := func(d rules.Derived) (out []string) {
		for _, x := range traitsOf(content, d).ExtraDamages {
			out = append(out, x.Line)
		}
		return out
	}
	if got := lines(rules.Derived{ExtraDamages: extra}); len(got) != 0 {
		t.Errorf("without the weapon: extra damages of %q, want none", got)
	}
	held := rules.Derived{ExtraDamages: extra, Attacks: []rules.Attack{{Key: key, Kind: "weapon"}}}
	if got := lines(held); !slices.Equal(got, []string{key}) {
		t.Errorf("with the weapon: extra damages of %q, want the one of %s", got, key)
	}
}
