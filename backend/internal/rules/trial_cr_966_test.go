package rules

import (
	"slices"
	"testing"
)

// The tiefling's Infernal Legacy on the derived sheet (#966). SRD 5.1, Tiefling, Infernal Legacy: the
// tiefling knows the Thaumaturgy cantrip; at 3rd level it casts Hellish Rebuke as a 2nd-level spell once
// with this trait and regains the ability on a long rest; at 5th level it casts Darkness once with this
// trait and regains the ability on a long rest; Charisma is the spellcasting ability for these spells.
// The sheet has the three spells with no typing, and each of the two limited ones has a use of its own.

// tieflingAt is a tiefling fighter of the level (a class with no spells of its own) with Charisma 14 and the
// tiefling's +2: 16, modifier +3. The proficiency bonus is +2 up to level 4 and +3 at level 5.
func tieflingAt(level int) Build {
	return Build{
		BaseScores: map[Ability]int{STR: 10, DEX: 12, CON: 13, INT: 10, WIS: 8, CHA: 14},
		Race:       "race:tiefling", Background: "background:acolyte", Languages: testLanguages,
		Classes: []ClassLevel{{Class: "class:fighter", Level: level}},
	}
}

const (
	thaumaturgyKey = "spell:thaumaturgy"
	rebukeKey      = "spell:hellish-rebuke"
	darknessKey    = "spell:darkness"
)

// spellOnTheSheet says the spell is on the derived sheet: in the list of the spells or among the granted
// spells, whichever way the content gives it.
func spellOnTheSheet(d Derived, key string) bool {
	return slices.ContainsFunc(d.Spells, func(s CharacterSpell) bool { return s.Spell.Key == key }) ||
		slices.ContainsFunc(d.GrantedSpells, func(g GrantedSpell) bool { return g.Spell.Key == key })
}

// resourceRow is the sheet's charges row of the key, or false.
func resourceRow(d Derived, key string) (Resource, bool) {
	i := slices.IndexFunc(d.Resources, func(r Resource) bool { return r.Key == key })
	if i < 0 {
		return Resource{}, false
	}
	return d.Resources[i], true
}

// The three spells come with their levels: Thaumaturgy from level 1, Hellish Rebuke from level 3, Darkness
// from level 5, with nothing typed on the sheet.
func TestTheInfernalLegacyPutsItsSpellsOnTheSheetFromTheirLevel(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, tc := range []struct {
		level               int
		thaumaturgy, rebuke bool
		darkness            bool
		what                string
	}{
		{1, true, false, false, "level 1: only the cantrip"},
		{2, true, false, false, "level 2: only the cantrip"},
		{3, true, true, false, "level 3: Hellish Rebuke comes"},
		{4, true, true, false, "level 4: no Darkness yet"},
		{5, true, true, true, "level 5: Darkness comes"},
	} {
		t.Run(tc.what, func(t *testing.T) {
			t.Parallel()
			d := Derive(tieflingAt(tc.level), c)
			for key, want := range map[string]bool{thaumaturgyKey: tc.thaumaturgy, rebukeKey: tc.rebuke, darknessKey: tc.darkness} {
				if got := spellOnTheSheet(d, key); got != want {
					t.Errorf("%s on the sheet of a level %d tiefling = %v, want %v", key, tc.level, got, want)
				}
			}
		})
	}
}

// Charisma is the casting ability of the three: a level 5 tiefling (proficiency +3, Charisma +3) casts them
// with a save DC of 8 + 3 + 3 = 14 and a spell attack of 3 + 3 = +6.
func TestTheInfernalLegacySpellsAreCastWithCharisma(t *testing.T) {
	t.Parallel()
	d := Derive(tieflingAt(5), loadForTest(t))
	for _, key := range []string{thaumaturgyKey, rebukeKey, darknessKey} {
		g, ok := grantedOf(d, key)
		if !ok {
			t.Errorf("%s is not among the granted spells of a level 5 tiefling: %v", key, d.GrantedSpells)
			continue
		}
		if g.Ability != CHA || g.SaveDC != 14 || g.AttackBonus != 6 {
			t.Errorf("%s: ability %q, DC %d, attack %+d; want cha, 14 and +6", key, g.Ability, g.SaveDC, g.AttackBonus)
		}
	}
}

// Thaumaturgy is at will; Hellish Rebuke is cast as a 2nd-level spell (SRD) and Darkness at its own level (2nd),
// each from a use of its own, one use a cast.
func TestTheInfernalLegacyCastsThaumaturgyAtWillAndTheOthersFromUsesOfTheirOwn(t *testing.T) {
	t.Parallel()
	d := Derive(tieflingAt(5), loadForTest(t))
	thaum, okT := grantedOf(d, thaumaturgyKey)
	rebuke, okR := grantedOf(d, rebukeKey)
	dark, okD := grantedOf(d, darknessKey)
	if !okT || !okR || !okD {
		t.Fatalf("granted spells = %v, want Thaumaturgy, Hellish Rebuke and Darkness", d.GrantedSpells)
	}
	if !thaum.AtWill || thaum.Resource != "" {
		t.Errorf("Thaumaturgy = %+v, want at will with no use", thaum)
	}
	if rebuke.AtWill || dark.AtWill || rebuke.Resource == "" || dark.Resource == "" || rebuke.Cost != 1 || dark.Cost != 1 {
		t.Errorf("Hellish Rebuke = %+v and Darkness = %+v, want one use a cast from a resource each", rebuke, dark)
	}
	if rebuke.Resource == dark.Resource {
		t.Errorf("Hellish Rebuke and Darkness share the use %q, want one each", rebuke.Resource)
	}
	if rebuke.CastLevel != 2 || dark.CastLevel != 2 {
		t.Errorf("cast levels = %d and %d, want both 2 (Hellish Rebuke as a 2nd-level spell)", rebuke.CastLevel, dark.CastLevel)
	}
}

// The sheet shows one charges row for each of the two uses: one use, back on a long rest and not on a short one.
func TestTheInfernalLegacyHasOneChargesRowForEachUseBackOnALongRest(t *testing.T) {
	t.Parallel()
	d := Derive(tieflingAt(5), loadForTest(t))
	rebuke, okR := grantedOf(d, rebukeKey)
	dark, okD := grantedOf(d, darknessKey)
	if !okR || !okD {
		t.Fatalf("granted spells = %v, want Hellish Rebuke and Darkness", d.GrantedSpells)
	}
	var rows []string
	for _, r := range d.Resources {
		if r.Source == rebuke.Source {
			rows = append(rows, r.Key)
		}
	}
	slices.Sort(rows)
	if want := []string{rebuke.Resource, dark.Resource}; !slices.Equal(rows, slices.Sorted(slices.Values(want))) {
		t.Errorf("the charges rows of %s = %v, want exactly the two uses %v", rebuke.Source, rows, want)
	}
	for name, key := range map[string]string{"Hellish Rebuke": rebuke.Resource, "Darkness": dark.Resource} {
		row, ok := resourceRow(d, key)
		if !ok || row.Max != 1 {
			t.Errorf("%s: the charges row %q = %+v (found %v), want one use", name, key, row, ok)
			continue
		}
		if RestRecovery(row.Recharge, RestShort) != RecoverNone || RestRecovery(row.Recharge, RestLong) != RecoverAll {
			t.Errorf("%s: recharge %q gives %v on a short rest and %v on a long one, want none and all",
				name, row.Recharge, RestRecovery(row.Recharge, RestShort), RestRecovery(row.Recharge, RestLong))
		}
	}
}

// Before level 3 and 5 the uses are not there: a level 3 tiefling has Hellish Rebuke's use and no Darkness.
func TestTheInfernalLegacyGivesDarknessItsUseOnlyFromLevelFive(t *testing.T) {
	t.Parallel()
	d := Derive(tieflingAt(3), loadForTest(t))
	g, ok := grantedOf(d, rebukeKey)
	if !ok || g.Resource == "" {
		t.Fatalf("Hellish Rebuke at level 3 = %+v (granted %v), want it with a use", g, ok)
	}
	if row, found := resourceRow(d, g.Resource); !found || row.Max != 1 {
		t.Errorf("the charges row of Hellish Rebuke at level 3 = %+v (found %v), want one use", row, found)
	}
	var rows []string
	for _, r := range d.Resources {
		if r.Source == g.Source {
			rows = append(rows, r.Key)
		}
	}
	if !slices.Equal(rows, []string{g.Resource}) {
		t.Errorf("the charges rows of %s at level 3 = %v, want only Hellish Rebuke's use %q", g.Source, rows, g.Resource)
	}
	if _, ok := grantedOf(d, darknessKey); ok {
		t.Error("Darkness is granted at level 3, before its level 5")
	}
}

// CONTRAST: the number a scene's raw Charisma check uses for a bard of the 10th level (Charisma 17 and the human's +1
// is 18, +4; Jack of All Trades adds half the proficiency bonus +4, which is 2): +6. The Counterspell check of
// the same bard shows this number (trial_cr_1116_test.go in play).
func TestASceneRawCheckOfABardAddsJackOfAllTrades(t *testing.T) {
	t.Parallel()
	b := Build{
		BaseScores: map[Ability]int{STR: 10, DEX: 12, CON: 13, INT: 10, WIS: 8, CHA: 17},
		Race:       "race:human", Background: "background:acolyte", Languages: testLanguages,
		Classes: []ClassLevel{{Class: "class:bard", Level: 10}},
	}
	opts, err := SceneOptions(Derive(b, loadForTest(t)), []SceneAction{{Key: "ability:cha"}})
	if err != nil || len(opts) != 1 || opts[0].Bonus != 6 {
		t.Errorf("SceneOptions() = %+v, %v; want a Charisma check of +6", opts, err)
	}
}
