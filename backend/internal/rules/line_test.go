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
