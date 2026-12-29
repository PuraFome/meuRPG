package rules

import "testing"

// A cantrip's attack line says what its spell attack is, and is no melee weapon.
func TestACantripLineCarriesItsSpellAttackType(t *testing.T) {
	t.Parallel()
	d := derivedWithBuild(t, func(b *Build) {
		b.Classes = []ClassLevel{{Class: "class:wizard", Level: 3}}
		b.Cantrips = []string{"spell:shocking-grasp", "spell:fire-bolt"}
	})
	want := map[string]string{"spell:shocking-grasp": "melee", "spell:fire-bolt": "ranged"}
	for _, a := range d.Attacks {
		if w, ok := want[a.Key]; ok {
			delete(want, a.Key)
			if a.SpellAttackType != w || a.Melee {
				t.Errorf("%s: type %q, melee %v; want %q and no melee weapon", a.Key, a.SpellAttackType, a.Melee, w)
			}
		}
	}
	if len(want) > 0 {
		t.Errorf("no attack lines for %v", want)
	}
}
