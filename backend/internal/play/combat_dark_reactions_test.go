package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A reaction that takes sight is not asked of one a cloud or a magical Darkness keeps from seeing, on a map without fog
// too (SRD 5.1, "that you can see").

func TestUnseen_NoCounterspellOfACasterInACloudOrDarkness(t *testing.T) {
	t.Parallel()
	for name, spell := range map[string]string{"a cloud": fogCloudKey, "Darkness": darknessKey, "nothing": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := counterFight(t)
			if spell != "" {
				a.zoneAt(t, spell, "Brisa", grid.Square{Col: 2, Row: 5}) // the Mago Sombrio's
			}
			res, err := a.cast(t, a.master, e, "Mago Sombrio", magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Toren", 3)}, noCastRoll)
			if err != nil {
				t.Fatalf("CastSpell() error = %v", err)
			}
			if held := res.GetCast() == nil; held != (spell == "") {
				t.Errorf("the cast held for a Counterspell = %v, want %v", held, spell == "")
			}
		})
	}
}

func TestUnseen_NoProtectionAgainstAnAttackerInACloudOrDarkness(t *testing.T) {
	t.Parallel()
	for name, spell := range map[string]string{"a cloud": fogCloudKey, "Darkness": darknessKey, "nothing": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := protectionFight(t, protector())
			if spell != "" {
				a.zoneAt(t, spell, "Brisa", grid.Square{Col: 4, Row: 3}) // the Goblin's
			}
			a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", inAppRoll)
			if asked := a.protectionWindow(t) != nil; asked != (spell == "") {
				t.Errorf("Protection asked = %v, want %v", asked, spell == "")
			}
		})
	}
}
