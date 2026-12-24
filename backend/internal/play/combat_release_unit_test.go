package play

import (
	"context"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// The release of a readied cantrip made with a weapon is rolled, as its attack on its turn is.
func TestAReadiedWeaponCantripIsNotRefusedAtItsRelease(t *testing.T) {
	t.Parallel()
	row := link.Attack{Key: "spell:lamina-de-brasa@mesa@equipment:dagger", CastSpellKey: "spell:lamina-de-brasa@mesa", WeaponKey: "equipment:dagger", Weapon: true, Melee: true}
	for name, readied := range map[string]*readiedUse{"on its turn": nil, "released": {}} {
		if err := (&attackFlow{attack: row, readied: readied}).checkAttack(context.Background()); err != nil {
			t.Errorf("%s: checkAttack() error = %v, want the roll", name, err)
		}
	}
}
