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

// The range every reader of the spell takes is the one of the attack row: the cast outside a combat and the
// combat's spell list call SpellReachFt with the spell's own data, so Eldritch Blast reaches 300 ft with the
// invocation and 120 ft without, whatever the reader.
func TestIssue962_EveryReaderOfEldritchBlastTakesTheSpearsRange(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	det, ok := c.SpellDetails("spell:eldritch-blast")
	if !ok {
		t.Fatal("no details for Eldritch Blast")
	}
	for _, spear := range []bool{false, true} {
		b := standard("class:warlock", 5)
		b.Cantrips = []string{"spell:eldritch-blast"}
		if spear {
			b.FeatureChoices = []string{eldritchSpearKey}
		}
		d := Derive(b, c)
		want := map[bool]int{false: 120, true: 300}[spear]
		if got := d.SpellReachFt(det.Spell.Key, det.AttackType, det.Range.Kind, det.Range.DistanceFt); got != want {
			t.Errorf("with Eldritch Spear = %v: the cast reaches %d ft, want %d", spear, got, want)
		}
		if row, _ := attackOf(d, "spell:eldritch-blast"); row.RangeFt != want {
			t.Errorf("with Eldritch Spear = %v: the attack row reaches %d ft, want %d", spear, row.RangeFt, want)
		}
	}
}

// Another source's range multiplier still applies on top: the invocation sets 300 ft, a feat that doubles the
// range of spell attacks makes it 600, and another cantrip is doubled from its own 120 ft.
func TestIssue962_ARangeMultiplierStillAppliesOnTopOfTheSpear(t *testing.T) {
	t.Parallel()
	c := sniperTable(t)
	b := standard("class:warlock", 5)
	b.Cantrips = []string{"spell:eldritch-blast", "spell:chill-touch"}
	b.FeatureChoices = []string{eldritchSpearKey}
	b.Feats = []string{spellSniperFeat}
	d := Derive(b, c)
	for key, want := range map[string]int{"spell:eldritch-blast": 600, "spell:chill-touch": 240} {
		if row, ok := attackOf(d, key); !ok || row.RangeFt != want {
			t.Errorf("%s: range %d ft (found %v), want %d", key, row.RangeFt, ok, want)
		}
	}
}
