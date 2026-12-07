package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// These tests check the sheet runner itself: each read of its full compare must fail a case that differs in
// that read and nothing else, and each way an expect can be wrong must fail.

// shProbe is a Derived with one entry in each list the runner reads, so a test can change one field.
func shProbe(t *testing.T, c *Content) (Build, Derived) {
	t.Helper()
	b := standard("class:fighter", 1)
	d := Derive(b, c)
	d.Attacks = []Attack{{
		Key: "attack:probe", Kind: "weapon", Melee: true, AttackBonus: 1, DamageType: "damage-type:slashing",
		DamageDice: DiceFormula{Count: 1, Sides: 6, Bonus: 2}, VersatileDice: DiceFormula{Count: 1, Sides: 8}, AmmunitionKey: "ammo:a",
	}}
	d.Senses = []Sense{{Key: "darkvision", RangeFt: 60}}
	d.Spellcasting = []Spellcasting{{Class: "class:wizard", SaveDC: 12, AttackBonus: 4}}
	d.GrantedSpells = []GrantedSpell{{Spell: SpellEntry{Key: "spell:g"}, Source: "trait:g"}}
	d.Flags = []string{"flag"}
	d.DamageReductions = []DamageReduction{{Source: "s", Amount: 1}}
	d.Hints = []Hint{{Mode: "bonus", Source: "a", Target: "t", Value: 1}, {Mode: "note", Source: "a", Target: "u"}}
	d.Resources = []Resource{{Key: "r", Max: 1}}
	d.SpellSlots = []int{1}
	d.PactMagic = &PactMagic{SlotLevel: 1, Slots: 1}
	d.Spells = []CharacterSpell{{Spell: SpellEntry{Key: "spell:s"}}}
	d.Languages = []NamedKey{{Key: "language:l"}}
	d.Issues = []Issue{{Code: "issue"}}
	d.Features = nil
	d.StatBlockConditionImmunities = nil
	return b, d
}

// shResistanceSource is a feature of the content that gives a resistance.
func shResistanceSource(t *testing.T, c *Content) string {
	t.Helper()
	b := standard("class:fighter", 1)
	b.Race = "race:dwarf"
	for _, r := range c.Resistances(Derive(b, c)) {
		return r.Source
	}
	t.Fatal("no resistance on a dwarf")
	return ""
}

func shEditFirst[T any](list []T, f func(*T)) []T {
	list = slices.Clone(list)
	f(&list[0])
	return list
}

func TestSheetScenarioRunnerSeesEachRead(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b, base := shProbe(t, c)
	resist := shResistanceSource(t, c)
	cases := []struct {
		read   string
		mutate func(d *Derived)
	}{
		{"armor_class", func(d *Derived) { d.ArmorClass++ }},
		{"initiative", func(d *Derived) { d.Initiative++ }},
		{"hit_points_max", func(d *Derived) { d.HitPointsMax++ }},
		{"hover", func(d *Derived) { d.Hover = !d.Hover }},
		{"ability_score", func(d *Derived) { d.Abilities = shEditFirst(d.Abilities, func(a *AbilityScore) { a.Score++ }) }},
		{"saving_throw", func(d *Derived) { d.SavingThrows = shEditFirst(d.SavingThrows, func(a *SavingThrow) { a.Bonus++ }) }},
		{"skill", func(d *Derived) { d.Skills = shEditFirst(d.Skills, func(a *Skill) { a.Bonus++ }) }},
		{"passive/perception", func(d *Derived) { d.PassivePerception++ }},
		{"passive/investigation", func(d *Derived) { d.PassiveInvestigation++ }},
		{"passive/insight", func(d *Derived) { d.PassiveInsight++ }},
		{"speed/walk", func(d *Derived) { d.SpeedWalkFt++ }},
		{"speed/fly", func(d *Derived) { d.SpeedFlyFt++ }},
		{"speed/swim", func(d *Derived) { d.SpeedSwimFt++ }},
		{"speed/climb", func(d *Derived) { d.SpeedClimbFt++ }},
		{"speed/burrow", func(d *Derived) { d.SpeedBurrowFt++ }},
		{"sense", func(d *Derived) { d.Senses = shEditFirst(d.Senses, func(a *Sense) { a.RangeFt++ }) }},
		{"spellcasting_attack_bonus", func(d *Derived) {
			d.Spellcasting = shEditFirst(d.Spellcasting, func(a *Spellcasting) { a.AttackBonus++ })
		}},
		{"spellcasting_save_dc", func(d *Derived) { d.Spellcasting = shEditFirst(d.Spellcasting, func(a *Spellcasting) { a.SaveDC++ }) }},
		{"weapon_attack", func(d *Derived) { d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.AttackBonus++ }) }},
		{"weapon_damage", func(d *Derived) { d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.DamageDice.Bonus++ }) }},
		{"weapon_dice", func(d *Derived) { d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.DamageDice.Sides++ }) }},
		{"weapon_versatile", func(d *Derived) { d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.VersatileDice.Sides++ }) }},
		{"weapon_type", func(d *Derived) {
			d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.DamageType = "damage-type:piercing" })
		}},
		{"ammunition", func(d *Derived) { d.Attacks = shEditFirst(d.Attacks, func(a *Attack) { a.AmmunitionKey = "ammo:b" }) }},
		{"count_total/resource:r", func(d *Derived) { d.Resources = shEditFirst(d.Resources, func(a *Resource) { a.Max++ }) }},
		{"count_total/resource:r", func(d *Derived) { d.Resources = shEditFirst(d.Resources, func(a *Resource) { a.Max = 99 }) }},
		{"count_total/hit_dice", func(d *Derived) { d.HitDice = shEditFirst(d.HitDice, func(a *HitDice) { a.Count++ }) }},
		{"count_total/spell_slots:1", func(d *Derived) { d.SpellSlots = []int{2} }},
		{"count_total/pact_slots", func(d *Derived) { d.PactMagic = &PactMagic{SlotLevel: 1, Slots: 2} }},
		{"count_total/pact_slot_level", func(d *Derived) { d.PactMagic = &PactMagic{SlotLevel: 2, Slots: 1} }},
		{"spell", func(d *Derived) { d.Spells = shEditFirst(d.Spells, func(a *CharacterSpell) { a.Prepared = true }) }},
		{"spell", func(d *Derived) { d.Spells = nil }},
		{"granted_spell", func(d *Derived) {
			d.GrantedSpells = shEditFirst(d.GrantedSpells, func(a *GrantedSpell) { a.Source = "trait:h" })
		}},
		{"language", func(d *Derived) { d.Languages = nil }},
		{"issue", func(d *Derived) { d.Issues = nil }},
		{"resistance", func(d *Derived) { d.Features = []Feature{{Key: resist}} }},
		{"condition_immunity", func(d *Derived) { d.StatBlockConditionImmunities = []string{"condition:poisoned"} }},
		{"damage_reduction", func(d *Derived) {
			d.DamageReductions = shEditFirst(d.DamageReductions, func(a *DamageReduction) { a.Amount = 5 })
		}},
		{"damage_reduction", func(d *Derived) {
			d.DamageReductions = shEditFirst(d.DamageReductions, func(a *DamageReduction) { a.Nonmagical = true })
		}},
		{"flag", func(d *Derived) { d.Flags = append(slices.Clone(d.Flags), "other") }},
		{"flag", func(d *Derived) { d.Flags = nil }},
		{"hint", func(d *Derived) { d.Hints = shEditFirst(d.Hints, func(a *Hint) { a.Value++ }) }},
		{"hint", func(d *Derived) {
			d.Hints = append(slices.Clone(d.Hints), Hint{Mode: "note", Source: "a", Target: "v"})
		}},
		{"hint", func(d *Derived) { d.Hints = d.Hints[1:] }},
		{"hint", func(d *Derived) { d.Hints = shEditFirst(d.Hints, func(a *Hint) { a.Mode = "advantage" }) }},
	}
	with := shSnapshot(c, b, base, "")
	for _, tc := range cases {
		d := base
		tc.mutate(&d)
		other := shSnapshot(c, b, d, "")
		diff := shDifferent(other, with)
		if len(diff) == 0 {
			t.Errorf("%s: the mutation moved no entry of the snapshot", tc.read)
			continue
		}
		for _, id := range diff {
			if !strings.HasPrefix(id, tc.read) {
				t.Errorf("%s: moved %s too", tc.read, id)
			}
		}
		problems := strings.Join(shCompare(nil, other, with), "\n")
		for _, id := range diff {
			if !strings.Contains(problems, "read "+id+":") {
				t.Errorf("%s: the runner does not fail on %s without an expect", tc.read, id)
			}
		}
	}
}

func TestSheetScenarioRunnerSeesChoicesAndLevelUp(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := standard("class:fighter", 1)
	d := Derive(b, c)
	other := b
	other.Race = "race:half-elf"
	if diff := shDifferent(shSnapshot(c, b, d, ""), shSnapshot(c, other, d, "")); len(diff) == 0 || !strings.HasPrefix(diff[0], "choice_offered/") {
		t.Errorf("the offered choices of two races: %v", diff)
	}
	b = standard("class:barbarian", 2)
	d = Derive(b, c)
	diff := shDifferent(shSnapshot(c, b, d, "class:barbarian"), shSnapshot(c, b, d, "class:fighter"))
	if len(diff) == 0 || !strings.HasPrefix(diff[0], "level_up/") {
		t.Errorf("the level up to another class: %v", diff)
	}
	if shCompare(nil, shSnapshot(c, b, d, "class:barbarian"), shSnapshot(c, b, d, "class:fighter")) == nil {
		t.Error("a level-up difference passed with no expect")
	}
}

func TestSheetScenarioKeysTellApartWhatDiffers(t *testing.T) {
	t.Parallel()
	a := Resistance{Source: "s", Kind: "resistance", While: ResistanceAlways}
	for name, r := range map[string]Resistance{
		"while": {Source: "s", Kind: "resistance", While: ResistanceWhileRage}, "kind": {Source: "s", Kind: "immunity"},
		"nonmagical": {Source: "s", Kind: "resistance", Nonmagical: true},
	} {
		if shResistanceKey(a) == shResistanceKey(r) {
			t.Errorf("%s: the resistance key does not tell it apart", name)
		}
	}
}

func shBool(v bool) *bool { return &v }

// TestSheetScenarioRunnerRefusesAWrongExpect feeds snapshots the runner could be wrongly satisfied by.
func TestSheetScenarioRunnerRefusesAWrongExpect(t *testing.T) {
	t.Parallel()
	choice := func(picks string) shEntry {
		return shEntry{Read: "choice_offered", Key: "k", Val: "options", Tags: []string{"source=s", "kind=options", "picks=" + picks}}
	}
	empty, with := shSnap{}, shSnap{}
	with["choice_offered/k"] = choice("2")
	with.add("hint", "note|src|tgt", true)
	with.add("armor_class", "", 14)
	with.add("spell", "spell:k", false)
	with.add("weapon_type", "a", "damage-type:piercing")
	cases := []struct {
		name   string
		expect scenariotest.Expect
		ok     bool
	}{
		{"hint without a target does not cover a targeted note", scenariotest.Expect{Read: "hint", Source: "src", Mode: "note", Gained: shBool(true)}, false},
		{"hint with its target", scenariotest.Expect{Read: "hint", Source: "src", Mode: "note", Target: "tgt", Gained: shBool(true)}, true},
		{"choice with other picks", scenariotest.Expect{Read: "choice_offered", Source: "s", Kind: "options", Picks: 1, Gained: shBool(true)}, false},
		{"choice with its picks", scenariotest.Expect{Read: "choice_offered", Source: "s", Kind: "options", Picks: 2, Gained: shBool(true)}, true},
		{"choice without picks", scenariotest.Expect{Read: "choice_offered", Source: "s", Kind: "options", Gained: shBool(true)}, false},
		{"unknown read", scenariotest.Expect{Read: "no_such_read", Gained: shBool(true)}, false},
		{"bad selector", scenariotest.Expect{Read: "armor_class", Code: "x", Value: []byte("14")}, false},
		{"prepared on an unprepared spell", scenariotest.Expect{Read: "spell", Key: "spell:k", Prepared: true, Gained: shBool(true)}, false},
		{"unprepared spell, no claim", scenariotest.Expect{Read: "spell", Key: "spell:k", Gained: shBool(true)}, true},
		{"value as a string", scenariotest.Expect{Read: "armor_class", Value: []byte(`"14"`)}, false},
		{"value as a number", scenariotest.Expect{Read: "armor_class", Value: []byte("14")}, true},
		{"value of a string", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"damage-type:piercing"`)}, true},
		{"value of another string", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"damage-type:slashing"`)}, false},
		{"value of another number", scenariotest.Expect{Read: "armor_class", Value: []byte("15")}, false},
	}
	for _, tc := range cases {
		// The ids the other cases leave uncovered are covered by naming them, so only this expect decides.
		covers := []scenariotest.Expect{tc.expect}
		for _, e := range []scenariotest.Expect{
			{Read: "choice_offered", Source: "s", Kind: "options", Picks: 2, Gained: shBool(true)},
			{Read: "hint", Source: "src", Mode: "note", Target: "tgt", Gained: shBool(true)},
			{Read: "armor_class", Value: []byte("14")},
			{Read: "spell", Key: "spell:k", Gained: shBool(true)},
			{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"damage-type:piercing"`)},
		} {
			if e.Read != tc.expect.Read {
				covers = append(covers, e)
			}
		}
		got := shCompare(covers, with, empty)
		if (len(got) == 0) != tc.ok {
			t.Errorf("%s: problems %v, want ok %v", tc.name, got, tc.ok)
		}
	}
}

func shNum(v float64) *float64 { return &v }

// shOnly compares two snapshots that hold nothing but the ids under test, so that only the expect decides.
func shOnly(expect scenariotest.Expect, with, without shSnap) []string {
	return shCompare([]scenariotest.Expect{expect}, with, without)
}

func TestSheetScenarioExpectChecks(t *testing.T) {
	t.Parallel()
	flagOn := func(on bool) shSnap {
		s := shSnap{}
		if on {
			s.add("flag", "f", true)
		}
		return s
	}
	armor := func(n int) shSnap {
		s := shSnap{}
		s.add("armor_class", "", n)
		return s
	}
	reduction := func(n int) shSnap {
		s := shSnap{}
		s.add("damage_reduction", "s|false", n)
		return s
	}
	gained, lost := scenariotest.Expect{Read: "flag", Key: "f", Gained: shBool(true)}, scenariotest.Expect{Read: "flag", Key: "f", Lost: shBool(true)}
	cases := []struct {
		name          string
		expect        scenariotest.Expect
		with, without shSnap
		ok            bool
	}{
		{"gained", gained, flagOn(true), flagOn(false), true},
		{"gained with the id on both sides", gained, flagOn(true), flagOn(true), false},
		{"gained with the id on neither side", gained, flagOn(false), flagOn(false), false},
		{"lost", lost, flagOn(false), flagOn(true), true},
		{"lost with the id only in the case", lost, flagOn(true), flagOn(false), false},
		{"lost with the id on both sides", lost, flagOn(true), flagOn(true), false},
		{"right delta", scenariotest.Expect{Read: "armor_class", Delta: shNum(2)}, armor(14), armor(12), true},
		{"wrong delta", scenariotest.Expect{Read: "armor_class", Delta: shNum(3)}, armor(14), armor(12), false},
		{"right delta of a damage reduction", scenariotest.Expect{Read: "damage_reduction", Source: "s", Delta: shNum(2)}, reduction(3), reduction(1), true},
		{"wrong delta of a damage reduction", scenariotest.Expect{Read: "damage_reduction", Source: "s", Delta: shNum(1)}, reduction(3), reduction(1), false},
	}
	for _, tc := range cases {
		if got := shOnly(tc.expect, tc.with, tc.without); (len(got) == 0) != tc.ok {
			t.Errorf("%s: problems %v, want ok %v", tc.name, got, tc.ok)
		}
	}
}

func TestSheetScenarioRefusesAnOpenSelector(t *testing.T) {
	t.Parallel()
	g := shBool(true)
	bad := []scenariotest.Expect{
		{Read: "weapon", Key: "a", Which: "attack", Gained: g},
		{Read: "weapon", Key: "a", Gained: g},
		{Read: "passive", Which: "wisdom", Gained: g},
		{Read: "level_up", Which: "asi", Gained: g},
		{Read: "spellcasting", Class: "c", Which: "dc", Gained: g},
		{Read: "weapon_attack", Which: "any", Gained: g},
		{Read: "weapon_damage", Which: "", Gained: g},
		{Read: "speed", Kind: "run", Gained: g},
		{Read: "choice_offered", Source: "s", Kind: "spell", Picks: 1, Gained: g},
		{Read: "saving_throw", Ability: "strength", Gained: g},
		{Read: "ability_score", Ability: "", Gained: g},
		{Read: "hint", Mode: "warning", Gained: g},
		{Read: "count_total", Count: "resource", Gained: g},
		{Read: "count_total", Count: "hit_dice:12", Gained: g},
		{Read: "count_total", Count: "spell_slots:10", Gained: g},
		{Read: "count_total", Count: "pact_slots:1", Gained: g},
		{Read: "count_total", Gained: g},
	}
	for _, e := range bad {
		if err := shValidate([]scenariotest.Expect{e}); err == nil {
			t.Errorf("%+v: validated", e)
		}
	}
	good := []scenariotest.Expect{
		{Read: "weapon", Key: "a", Which: "damage_type", Gained: g},
		{Read: "passive", Which: "insight", Gained: g},
		{Read: "level_up", Which: "subclass_due", Gained: g},
		{Read: "spellcasting", Class: "c", Gained: g},
		{Read: "spellcasting", Class: "c", Which: "save_dc", Gained: g},
		{Read: "weapon_attack", Which: "ranged", Gained: g},
		{Read: "speed", Kind: "burrow", Gained: g},
		{Read: "choice_offered", Source: "s", Kind: "enemy", Picks: 1, Gained: g},
		{Read: "saving_throw", Ability: "all", Gained: g},
		{Read: "hint", Source: "s", Gained: g},
		{Read: "count_total", Count: "resource:ki", Gained: g},
		{Read: "count_total", Count: "hit_dice:d10", Gained: g},
		{Read: "count_total", Count: "spell_slots:9", Gained: g},
		{Read: "count_total", Count: "pact_slot_level", Gained: g},
	}
	for _, e := range good {
		if err := shValidate([]scenariotest.Expect{e}); err != nil {
			t.Errorf("%+v: %v", e, err)
		}
	}
}

func TestSheetScenarioWeaponKeyMustExist(t *testing.T) {
	t.Parallel()
	with := shSnap{}
	with.add("weapon_dice", "attack:a", "1d6")
	for key, ok := range map[string]bool{"attack:a": true, "attack:none": false} {
		e := scenariotest.Expect{Read: "weapon", Key: key, Which: "damage_dice", Value: []byte(`""`)}
		if key == "attack:a" {
			e.Value = []byte(`"1d6"`)
		}
		// The line that exists is covered by naming it, so only the expect on the key under test decides.
		covers := []scenariotest.Expect{e, {Read: "weapon", Key: "attack:a", Which: "damage_dice", Value: []byte(`"1d6"`)}}
		if got := shCompare(covers, with, shSnap{}); (len(got) == 0) != ok {
			t.Errorf("%s: problems %v, want ok %v", key, got, ok)
		}
	}
}

func TestSheetScenarioFailsWhenTheLevelUpFailsInTheCase(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	base := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1}}, Race: "race:human", LevelUpTo: "class:nonesuch"}
	other := base
	other.Armor = "equipment:leather-armor"
	got, _ := sheetCaseProblems(c, scenariotest.Scenario{Setup: base, Contrast: other})
	if text := strings.Join(got, "\n"); !strings.Contains(text, "level up to class:nonesuch failed") {
		t.Errorf("problems %q do not name the failed level up", text)
	}
}

// No owner of the SRD content gives two resistances of one id or two condition immunities of one source, so
// this checks the helper that merges them, not the snapshot of a character.
func TestSheetScenarioImmunitiesHelperUnionsOneId(t *testing.T) {
	t.Parallel()
	s := shSnap{}
	shImmunities(s,
		[]Resistance{{Source: "s", DamageTypes: []string{"cold", "fire"}}, {Source: "s", DamageTypes: []string{"fire"}}},
		[]ConditionImmunity{{Source: "s", Conditions: []string{"charmed"}}, {Source: "s", Conditions: []string{"frightened"}}})
	if got := s["resistance/s||false|"].Val; got != "cold,fire" {
		t.Errorf("resistances of one id %v, want cold,fire", got)
	}
	if got := s["condition_immunity/s"].Val; got != "charmed,frightened" {
		t.Errorf("condition immunities of one id %v, want charmed,frightened", got)
	}
}

func TestSheetScenarioUnionsOneId(t *testing.T) {
	t.Parallel()
	s := shSnap{}
	s.addUnion("resistance", "k", []string{"b", "a"})
	s.addUnion("resistance", "k", []string{"c", "a"})
	if got := s["resistance/k"].Val; got != "a,b,c" {
		t.Errorf("union %v, want a,b,c", got)
	}
	s.addUnion("condition_immunity", "k", nil)
	s.addUnion("condition_immunity", "k", []string{"x"})
	if got := s["condition_immunity/k"].Val; got != "x" {
		t.Errorf("union with an empty list %v, want x", got)
	}
}

func TestSheetScenarioMovedReadsLeaveOutTheLevelUpError(t *testing.T) {
	t.Parallel()
	failed := shSnap{}
	failed.add("level_up", "error", "no such class")
	failed.add("speed", "walk", 30)
	ok := shSnap{}
	ok.add("level_up", "subclass_due", true)
	ok.add("level_up", "ability_score_improvement", false)
	ok.add("speed", "walk", 30)
	other := shSnap{}
	other.add("speed", "walk", 35)
	// The other side's level-up fails, or the case's does: no level-up id counts as moved either way.
	for name, pair := range map[string][2]shSnap{"bare fails": {ok, failed}, "case fails": {failed, ok}} {
		if got := shMovedReads(pair[0], pair[1]); len(got) != 0 {
			t.Errorf("%s: moved %v", name, got)
		}
	}
	both := shSnap{"level_up/error": failed["level_up/error"], "speed/walk": other["speed/walk"]}
	// Two reads move at once: both are named, once each, sorted.
	twice := shSnap{"speed/walk": other["speed/walk"], "armor_class/value": {Read: "armor_class", Key: "value", Val: 11}}
	if got := shMovedReads(shSnap{"speed/walk": ok["speed/walk"], "armor_class/value": {Read: "armor_class", Key: "value", Val: 10}}, twice); !slices.Equal(got, []string{"armor_class", "speed"}) {
		t.Errorf("two reads moved: %v, want armor_class, speed", got)
	}
	if got := shMovedReads(ok, both); !slices.Equal(got, []string{"speed"}) {
		t.Errorf("a failing level-up hides a speed that moved: %v", got)
	}
	// Both level-ups work: their reads count.
	okOther := shSnap{"level_up/subclass_due": shEntry{Read: "level_up", Key: "subclass_due", Val: false}}
	if got := shMovedReads(ok, okOther); !slices.Contains(got, "level_up") {
		t.Errorf("a level-up that works moved %v", got)
	}
}

func TestSheetScenarioDeltaOfADamageReduction(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b, base := shProbe(t, c)
	more := base
	more.DamageReductions = shEditFirst(base.DamageReductions, func(a *DamageReduction) { a.Amount = 3 })
	with, without := shSnapshot(c, b, more, ""), shSnapshot(c, b, base, "")
	for delta, ok := range map[float64]bool{2: true, 1: false} {
		got := shOnly(scenariotest.Expect{Read: "damage_reduction", Source: "s", Delta: shNum(delta)}, with, without)
		if (len(got) == 0) != ok {
			t.Errorf("delta %v: problems %v, want ok %v", delta, got, ok)
		}
	}
}

func TestSheetScenarioRefusesAContrastThatChangesNothing(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	base := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1}}, Race: "race:human"}
	scores := base
	scores.Scores = map[string]int{"str": 15, "dex": 14, "con": 13, "int": 12, "wis": 10, "cha": 8}
	background := base
	background.Background = "background:acolyte"
	emptyWeapons := base
	emptyWeapons.Weapons = []string{}
	up := base
	up.LevelUpTo = "class:fighter"
	zeroBonus, emptyOwner := base, base
	zeroBonus.Choices.AbilityBonuses = map[string]int{"str": 0}
	emptyOwner.Choices.Languages = map[string][]string{"o": {}}
	emptyTools := base
	emptyTools.Choices.Tools = map[string][]string{"o": {}}
	// Marks and bonuses across weapons, in another order.
	pair, marks, marksReordered, bonuses, bonusesReordered := base, base, base, base, base
	pair.Weapons = []string{"equipment:dagger", "equipment:handaxe"}
	marks.Weapons, marksReordered.Weapons, bonuses.Weapons, bonusesReordered.Weapons = pair.Weapons, pair.Weapons, pair.Weapons, pair.Weapons
	marks.WeaponMarks = []scenariotest.WeaponMark{{Weapon: "equipment:dagger", Silvered: true}, {Weapon: "equipment:handaxe", Magical: true}}
	marksReordered.WeaponMarks = []scenariotest.WeaponMark{marks.WeaponMarks[1], marks.WeaponMarks[0]}
	bonuses.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:dagger", Bonus: 1}, {Key: "equipment:handaxe", Bonus: 2}}
	bonusesReordered.ItemBonuses = []scenariotest.ItemBonus{bonuses.ItemBonuses[1], bonuses.ItemBonuses[0]}
	cases := map[string]scenariotest.Scenario{
		"an ability bonus of 0":          {Setup: base, Contrast: zeroBonus},
		"an owner of languages and none": {Setup: base, Contrast: emptyOwner},
		"an owner of tools and none":     {Setup: base, Contrast: emptyTools},
		"default scores written out":     {Setup: base, Contrast: scores},
		"default background written out": {Setup: base, Contrast: background},
		"an empty list":                  {Setup: base, Contrast: emptyWeapons},
		"marks in another order":         {Setup: marks, Contrast: marksReordered},
		"bonuses in another order":       {Setup: bonuses, Contrast: bonusesReordered},
		"same, written out":              {Setup: base, Contrast: scores, Same: true},
	}
	// Each list Derive reads as a set, in another order, with keys the content has: the sort of that list alone makes
	// the sides one character. (No feats: the SRD has one, and a sheet cannot list a feat twice.)
	for name, list := range map[string]struct {
		class string
		get   func(*scenariotest.Setup) *[]string
		keys  []string
	}{
		"weapons":         {"class:fighter", func(s *scenariotest.Setup) *[]string { return &s.Weapons }, []string{"equipment:dagger", "equipment:handaxe"}},
		"skills":          {"class:fighter", func(s *scenariotest.Setup) *[]string { return &s.Choices.Skills }, []string{"skill:athletics", "skill:perception"}},
		"expertise":       {"class:rogue", func(s *scenariotest.Setup) *[]string { return &s.Choices.Expertise }, []string{"skill:stealth", "skill:perception"}},
		"cantrips":        {"class:wizard", func(s *scenariotest.Setup) *[]string { return &s.Choices.Cantrips }, []string{"spell:fire-bolt", "spell:light"}},
		"prepared spells": {"class:wizard", func(s *scenariotest.Setup) *[]string { return &s.Choices.SpellsPrepared }, []string{"spell:magic-missile", "spell:shield"}},
	} {
		in := scenariotest.Setup{Classes: []scenariotest.Class{{Class: list.class, Level: 1}}, Race: "race:human"}
		out := in
		*list.get(&in), *list.get(&out) = list.keys, []string{list.keys[1], list.keys[0]}
		cases[name+" in another order"] = scenariotest.Scenario{Setup: in, Contrast: out}
	}
	for name, s := range cases {
		got, _ := sheetCaseProblems(c, s)
		if text := strings.Join(got, "\n"); !strings.Contains(text, "builds the same character") {
			t.Errorf("%s: problems %q", name, text)
		}
	}
	// A contrast that only differs in its level-up target is a contrast.
	got, _ := sheetCaseProblems(c, scenariotest.Scenario{Setup: up, Contrast: base, Same: true})
	if text := strings.Join(got, "\n"); strings.Contains(text, "builds the same character") {
		t.Errorf("a contrast with another level-up target: %q", text)
	}
}

// TestSheetScenarioValidateRefusesAnInvalidSide checks that each side goes through Validate before the build compare,
// and that the case fails with Validate's field and reason, not as a contrast that changes nothing.
func TestSheetScenarioValidateRefusesAnInvalidSide(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	base := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1}}, Race: "race:human"}
	armed := base
	armed.Weapons = []string{"equipment:dagger"}
	with := func(edit func(*scenariotest.Setup)) scenariotest.Setup {
		s := armed
		edit(&s)
		return s
	}
	for name, tc := range map[string]struct {
		s    scenariotest.Scenario
		want []string
	}{
		"a weapon mark with no flag": {scenariotest.Scenario{Setup: armed, Contrast: with(func(s *scenariotest.Setup) {
			s.WeaponMarks = []scenariotest.WeaponMark{{Weapon: "equipment:dagger"}}
		})}, []string{"the contrast is refused by Validate", "full.weapon_marks[0]", "marks nothing"}},
		"an item bonus of 0": {scenariotest.Scenario{Setup: armed, Contrast: with(func(s *scenariotest.Setup) {
			s.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:dagger"}}
		})}, []string{"full.item_bonuses[0].bonus", "must be from 1"}},
		"a mark on a weapon not carried": {scenariotest.Scenario{Setup: armed, Contrast: with(func(s *scenariotest.Setup) {
			s.WeaponMarks = []scenariotest.WeaponMark{{Weapon: "equipment:spear", Silvered: true}}
		})}, []string{"full.weapon_marks[0].weapon_key", "is not one of the weapon_keys"}},
		"a bonus on a weapon not carried": {scenariotest.Scenario{Setup: armed, Contrast: with(func(s *scenariotest.Setup) {
			s.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:spear", Bonus: 1}}
		})}, []string{"full.item_bonuses[0].key", "is not the sheet's armor"}},
		"bonuses repeating a key, one of them 0": {scenariotest.Scenario{Setup: with(func(s *scenariotest.Setup) {
			s.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:dagger", Bonus: 2}}
		}), Contrast: with(func(s *scenariotest.Setup) {
			s.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:dagger", Bonus: 2}, {Key: "equipment:dagger"}}
		})}, []string{"the contrast is refused by Validate", "full.item_bonuses[1].key", "repeats an entry"}},
		"a same case with a bonus of -1": {scenariotest.Scenario{Setup: armed, Same: true, Contrast: with(func(s *scenariotest.Setup) {
			s.ItemBonuses = []scenariotest.ItemBonus{{Key: "equipment:dagger", Bonus: -1}}
		})}, []string{"the contrast is refused by Validate", "full.item_bonuses[0].bonus"}},
		"a case that is refused": {scenariotest.Scenario{Setup: with(func(s *scenariotest.Setup) {
			s.Race = "race:nonesuch"
		}), Contrast: armed}, []string{"the case is refused by Validate", "full.race_key"}},
	} {
		got, _ := sheetCaseProblems(c, tc.s)
		text := strings.Join(got, "\n")
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s: problems %q lack %q", name, text, w)
			}
		}
		if strings.Contains(text, "builds the same character") {
			t.Errorf("%s: refused as the same character, not by Validate: %q", name, text)
		}
	}
}

func TestSheetScenarioLineKeyMustExist(t *testing.T) {
	t.Parallel()
	with := shSnap{}
	with.add("ammunition", "attack:a", "ammo:x")
	with.add("skill", "skill:a", 3)
	for _, tc := range []struct {
		name   string
		expect scenariotest.Expect
		ok     bool
	}{
		{"ammunition line", scenariotest.Expect{Read: "ammunition", Key: "attack:a", Value: []byte(`"ammo:x"`)}, true},
		{"ammunition line that is on neither side", scenariotest.Expect{Read: "ammunition", Key: "attack:none", Value: []byte(`""`)}, false},
		{"skill", scenariotest.Expect{Read: "skill", Key: "skill:a", Value: []byte("3")}, true},
		{"skill that is on neither side", scenariotest.Expect{Read: "skill", Key: "skill:none", Value: []byte(`""`)}, false},
		{"level-up read of a setup with no level_up_to", scenariotest.Expect{Read: "level_up", Which: "subclass_due", Value: []byte(`""`)}, false},
	} {
		// The lines that exist are covered by naming them, so only the expect under test decides.
		covers := []scenariotest.Expect{
			tc.expect,
			{Read: "ammunition", Key: "attack:a", Value: []byte(`"ammo:x"`)},
			{Read: "skill", Key: "skill:a", Value: []byte("3")},
		}
		if got := shCompare(covers, with, shSnap{}); (len(got) == 0) != tc.ok {
			t.Errorf("%s: problems %v, want ok %v", tc.name, got, tc.ok)
		}
	}
}

func TestSheetScenarioKeysMustBeKeysOfTheContent(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, tc := range []struct {
		name   string
		expect scenariotest.Expect
		ok     bool
	}{
		{"spell", scenariotest.Expect{Read: "spell", Key: "spell:bless"}, true},
		{"misspelled spell", scenariotest.Expect{Read: "spell", Key: "spell:blesss", Value: []byte(`""`)}, false},
		{"language", scenariotest.Expect{Read: "language", Key: "language:dwarvish"}, true},
		{"misspelled language", scenariotest.Expect{Read: "language", Key: "language:dwarvis", Value: []byte(`""`)}, false},
		{"skill", scenariotest.Expect{Read: "skill", Key: "skill:athletics"}, true},
		{"all skills", scenariotest.Expect{Read: "skill", Key: "all"}, true},
		{"misspelled skill", scenariotest.Expect{Read: "skill", Key: "skill:athletic"}, false},
		{"sense", scenariotest.Expect{Read: "sense", Key: "darkvision"}, true},
		{"resource", scenariotest.Expect{Read: "count_total", Count: "resource:ki"}, true},
		{"misspelled resource", scenariotest.Expect{Read: "count_total", Count: "resource:kii", Value: []byte(`""`)}, false},
		{"misspelled sense", scenariotest.Expect{Read: "sense", Key: "darkvison", Value: []byte(`""`)}, false},
		{"granted spell", scenariotest.Expect{Read: "granted_spell", Key: "spell:bless", Source: "feature:ki"}, true},
		{"misspelled granted spell", scenariotest.Expect{Read: "granted_spell", Key: "spell:bles", Source: "feature:ki"}, false},
		{"misspelled source of a granted spell", scenariotest.Expect{Read: "granted_spell", Key: "spell:bless", Source: "feature:kii"}, false},
		{"resistance source", scenariotest.Expect{Read: "resistance", Source: "trait:dwarven-resilience"}, true},
		{"misspelled resistance source", scenariotest.Expect{Read: "resistance", Source: "trait:dwarven-resilienc"}, false},
		{"misspelled condition immunity source", scenariotest.Expect{Read: "condition_immunity", Source: "feature:nonesuch"}, false},
		{"misspelled damage reduction source", scenariotest.Expect{Read: "damage_reduction", Source: "feature:nonesuch"}, false},
		{"hint source", scenariotest.Expect{Read: "hint", Source: "feature:ki"}, true},
		{"misspelled hint source", scenariotest.Expect{Read: "hint", Source: "feature:kii"}, false},
		{"misspelled choice source", scenariotest.Expect{Read: "choice_offered", Source: "feature:kii"}, false},
		{"class", scenariotest.Expect{Read: "spellcasting", Class: "class:wizard"}, true},
		{"misspelled class", scenariotest.Expect{Read: "spellcasting", Class: "class:wizrd"}, false},
		{"damage type", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"damage-type:piercing"`)}, true},
		{"misspelled damage type", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"damage-type:piercng"`)}, false},
		{"no damage type", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`""`)}, true},
	} {
		if got := shVocabulary(c, []scenariotest.Expect{tc.expect}); (len(got) == 0) != tc.ok {
			t.Errorf("%s: problems %v, want ok %v", tc.name, got, tc.ok)
		}
	}
}

func TestSheetScenarioKeysMustBeOfTheirKind(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, tc := range []struct {
		name   string
		expect scenariotest.Expect
	}{
		{"a feature as a spell", scenariotest.Expect{Read: "spell", Key: "feature:ki", Value: []byte(`""`)}},
		{"a spell as a language", scenariotest.Expect{Read: "language", Key: "spell:bless", Value: []byte(`""`)}},
		{"a spell as a skill", scenariotest.Expect{Read: "skill", Key: "spell:bless", Value: []byte(`""`)}},
		{"a feature as a class", scenariotest.Expect{Read: "spellcasting", Class: "feature:ki", Value: []byte(`""`)}},
		{"a spell as a granted spell", scenariotest.Expect{Read: "granted_spell", Key: "feature:ki", Source: "feature:primal-champion"}},
		{"a spell as a damage type", scenariotest.Expect{Read: "weapon", Key: "a", Which: "damage_type", Value: []byte(`"spell:bless"`)}},
	} {
		if got := shVocabulary(c, []scenariotest.Expect{tc.expect}); len(got) == 0 {
			t.Errorf("%s: no problem", tc.name)
		}
	}
}

func TestSheetScenarioFlagMustBeOnTheMenu(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for key, ok := range map[string]bool{"never_surprised": true, "ignore_difficult_terrain": true, "never_surprisd": false} {
		got := shVocabulary(c, []scenariotest.Expect{{Read: "flag", Key: key, Value: []byte(`""`)}})
		if (len(got) == 0) != ok {
			t.Errorf("flag %s: problems %v, want ok %v", key, got, ok)
		}
	}
}

func TestSheetScenarioVocabularyProblemsAreSorted(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	list := []scenariotest.Expect{{Read: "granted_spell", Key: "spell:zzz", Source: "feature:aaa", Value: []byte(`""`)}}
	for range 20 {
		got := shVocabulary(c, list)
		if len(got) != 2 || !slices.IsSorted(got) {
			t.Fatalf("problems %q: want two, sorted", got)
		}
	}
}

func TestSheetScenarioFailsOnAKeyOfNoContent(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	base := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1}}, Race: "race:human"}
	other := base
	other.Race = "race:dwarf"
	s := scenariotest.Scenario{Setup: base, Contrast: other, Expect: []scenariotest.Expect{
		{Read: "speed", Kind: "walk", Delta: shNum(-5)},
		{Read: "spell", Key: "spell:blesss", Value: []byte(`""`)},
	}}
	if got, _ := sheetCaseProblems(c, s); !strings.Contains(strings.Join(got, "\n"), "no key of the content") {
		t.Errorf("problems %v", got)
	}
}

// TestSheetScenarioKnownSpellsKeepTheirOrder checks that the order of the spells known is a difference: a human bard
// 10 spends its two Magical Secrets on the first two spells off its list and is refused the third, so the order names
// the spell refused (the snapshot reads an issue by its code only, so the difference is pinned on the issue itself).
func TestSheetScenarioKnownSpellsKeepTheirOrder(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	bard := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:bard", Level: 10}}, Race: "race:human"}
	first, last := bard, bard
	first.Choices.SpellsKnown = []string{"spell:darkness", "spell:fireball", "spell:counterspell"}
	last.Choices.SpellsKnown = []string{"spell:fireball", "spell:counterspell", "spell:darkness"}
	got, _ := sheetCaseProblems(c, scenariotest.Scenario{Setup: first, Contrast: last})
	if text := strings.Join(got, "\n"); strings.Contains(text, "builds the same character") {
		t.Errorf("the order of the known spells was treated as no difference: %q", text)
	}
	refused := func(s scenariotest.Setup) []string {
		var out []string
		for _, i := range Derive(sheetBuild(s), c).Issues {
			if i.Code == IssueSpellNotOnList {
				out = append(out, i.Field+": "+i.Message)
			}
		}
		return out
	}
	if a, b := refused(first), refused(last); !slices.Equal(a, []string{"full.known_spell_keys[2]: Contramágica não está na lista de magias do personagem."}) ||
		!slices.Equal(b, []string{"full.known_spell_keys[2]: Escuridão não está na lista de magias do personagem."}) {
		t.Errorf("refused with darkness first %q, last %q: want Counterspell refused, then Darkness, both at [2]", a, b)
	}
}
