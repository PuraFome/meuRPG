package link

import "testing"

func TestWhichHitsOfferARider(t *testing.T) {
	t.Parallel()
	dagger := Attack{Key: "equipment:dagger", Weapon: true}
	made := Attack{Key: "spell:toque@mesa@equipment:dagger", WeaponKey: "equipment:dagger", Weapon: true}
	unarmed := Attack{Key: "attack:unarmed-strike", Weapon: true}
	blast := Attack{Key: "spell:eldritch-blast", Spell: true}
	for _, tc := range []struct {
		line string
		a    Attack
		want bool
	}{
		{"", dagger, true},
		{"", made, true},
		{"", unarmed, true},
		{"", blast, false},
		{"equipment:dagger", dagger, true},
		{"equipment:dagger", made, true},
		{"equipment:dagger", unarmed, false},
		{"spell:eldritch-blast", blast, true},
		{"spell:eldritch-blast", dagger, false},
	} {
		if got := (HitRider{Line: tc.line}).OfferedBy(tc.a); got != tc.want {
			t.Errorf("line %q, hit %q: offered = %v, want %v", tc.line, tc.a.Key, got, tc.want)
		}
	}
}
