package rules

import "testing"

// The line of weapon_rule and extra_damage as the content compiles it. Every name is invented.
func TestExtraDamageLineIsDerivedAsTheLinesKeyAndName(t *testing.T) {
	t.Parallel()
	gauntlets := biteEffect("str")
	gauntlets.AttackName = "Manoplas do Trovão"
	for _, tc := range []struct{ line, key, name string }{
		{"manoplas do trovao", NaturalAttackKey(stateFeature, 1), "Manoplas do Trovão"},
		{UnarmedStrikeKey, UnarmedStrikeKey, ""},
		{"equipment:dagger", "equipment:dagger", ""},
	} {
		c := withOverlay(t, stateOverlay([]Effect{gauntlets, {Type: "extra_damage", Applies: ExtraDamageAnyTarget, Value: "2", Line: tc.line}}))
		d := Derive(ruleBuild(), c)
		if len(d.ExtraDamages) != 1 || d.ExtraDamages[0].Line != tc.key {
			t.Fatalf("%s: extra damages = %+v, want one on %s", tc.line, d.ExtraDamages, tc.key)
		}
		if got := d.ExtraDamages[0].LineNamePT; got == "" || tc.name != "" && got != tc.name {
			t.Errorf("%s: line name = %q, want %q", tc.line, got, tc.name)
		}
	}
}

// A weapon_rule whose line is a natural_attack's, or the unarmed strike's, changes that line and no other.
func TestAWeaponRuleWithALineChangesThatLineAlone(t *testing.T) {
	t.Parallel()
	bite := biteEffect("str")
	plain := Derive(ruleBuild(), withOverlay(t, stateOverlay([]Effect{bite})))
	for _, tc := range []struct{ line, key string }{
		{"mordida de teste", NaturalAttackKey(stateFeature, 1)},
		{UnarmedStrikeKey, UnarmedStrikeKey},
	} {
		rule := Effect{Type: "weapon_rule", Weapon: WeaponAny, Line: tc.line, AttackBonus: 2}
		d := Derive(ruleBuild(), withOverlay(t, stateOverlay([]Effect{bite, rule})))
		if len(d.Attacks) != len(plain.Attacks) {
			t.Fatalf("%s: %d lines, want %d", tc.line, len(d.Attacks), len(plain.Attacks))
		}
		for i, a := range d.Attacks {
			want := plain.Attacks[i].AttackBonus
			if a.Key == tc.key {
				want += 2
			}
			if a.AttackBonus != want {
				t.Errorf("%s: %s attack bonus = %d, want %d", tc.line, a.Key, a.AttackBonus, want)
			}
		}
		if _, ok := attackOf(d, tc.key); !ok {
			t.Errorf("%s: no line %s", tc.line, tc.key)
		}
	}
}
