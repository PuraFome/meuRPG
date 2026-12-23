package link

import "testing"

// A reader who does not see the attacker is told the weapon's line of a cantrip made with it.
func TestToldLine(t *testing.T) {
	t.Parallel()
	row := "spell:lamina-de-brasa@mesa@equipment:dagger"
	lines := []Attack{
		{Key: "equipment:dagger", Name: "Adaga"},
		{Key: row, Name: "Lâmina de Brasa com Adaga", CastSpellKey: "spell:lamina-de-brasa@mesa", WeaponKey: "equipment:dagger"},
	}
	for _, tc := range []struct {
		key, wantKey, wantName string
		seen                   bool
	}{
		{row, row, "Lâmina de Brasa com Adaga", true},
		{row, "equipment:dagger", "Adaga", false},
		{"equipment:dagger", "equipment:dagger", "Adaga", false},
		{"spell:fire-bolt", "spell:fire-bolt", "", false},
	} {
		if key, name := ToldLine(lines, tc.key, tc.seen); key != tc.wantKey || name != tc.wantName {
			t.Errorf("ToldLine(%q, seen %v) = %q, %q; want %q, %q", tc.key, tc.seen, key, name, tc.wantKey, tc.wantName)
		}
	}
}
