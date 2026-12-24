package statblock

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// This test needs no database.

// One light weapon and the cantrip made with it are one light weapon.
func TestLightMeleeCountsNoCantripLine(t *testing.T) {
	t.Parallel()
	dagger := link.Attack{Key: "equipment:dagger", Melee: true, Light: true}
	row := dagger
	row.Key, row.CastSpellKey, row.WeaponKey = "spell:x@mesa@equipment:dagger", "spell:x@mesa", dagger.Key
	if got := LightMelee(link.Sheet{Attacks: []link.Attack{dagger, row}}); got != 1 {
		t.Errorf("light melee weapons = %d, want 1", got)
	}
}
