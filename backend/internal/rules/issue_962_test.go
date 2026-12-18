package rules

import "testing"

// #962: Eldritch Spear makes Eldritch Blast reach 300 feet (SRD 5.1, Warlock, Eldritch Invocations: "Eldritch Spear").
// The attack row of the cantrip must say so at every warlock level, and only with the invocation picked; another
// cantrip keeps its own range.

const eldritchSpearKey = "feature:eldritch-invocation-eldritch-spear"

// warlockWith derives a warlock of the level with the cantrip, and with Eldritch Spear when spear is true.
func warlockWith(t *testing.T, c *Content, level int, cantrip string, spear bool) Attack {
	t.Helper()
	b := standard("class:warlock", level)
	b.Cantrips = []string{"spell:" + cantrip}
	if spear {
		b.FeatureChoices = []string{eldritchSpearKey}
	}
	d := Derive(b, c)
	if hasFeature(d, eldritchSpearKey) != spear {
		t.Fatalf("level %d: the sheet has Eldritch Spear = %v, want %v", level, !spear, spear)
	}
	a, ok := attackOf(d, "spell:"+cantrip)
	if !ok {
		t.Fatalf("level %d: no attack row for %s", level, cantrip)
	}
	return a
}

// With Eldritch Spear the Eldritch Blast row reaches 300 ft at warlock levels 2, 5, 11 and 17; without it, 120 ft.
func TestIssue962_EldritchSpearGivesEldritchBlast300Feet(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, level := range []int{2, 5, 11, 17} {
		if got := warlockWith(t, c, level, "eldritch-blast", true).RangeFt; got != 300 {
			t.Errorf("level %d with Eldritch Spear: Eldritch Blast range = %d ft, want 300", level, got)
		}
		if got := warlockWith(t, c, level, "eldritch-blast", false).RangeFt; got != 120 {
			t.Errorf("level %d without it: Eldritch Blast range = %d ft, want 120", level, got)
		}
	}
}

// Eldritch Spear changes Eldritch Blast alone: another cantrip with an attack roll keeps its range.
func TestIssue962_EldritchSpearLeavesAnotherCantripsRangeAlone(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, spear := range []bool{false, true} {
		if got := warlockWith(t, c, 5, "chill-touch", spear).RangeFt; got != 120 {
			t.Errorf("Chill Touch range with Eldritch Spear = %v: %d ft, want 120", spear, got)
		}
	}
}
