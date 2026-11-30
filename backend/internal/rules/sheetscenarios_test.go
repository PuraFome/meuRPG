package rules

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/platform/scenariotest"
)

// The sheet scenarios (testdata/scenarios/sheet, frozen) say what each rule row does on the sheet. A scenario
// is a character built only from its setup and the defaults below, and a contrast: the same character with
// some fields replaced or removed. Every read of the sheet is compared between the two sides; each expect
// covers the reads it names, and any difference no expect covers fails the case. Choices the setup does not
// name stay open.

const sheetScenarioDir = "testdata/scenarios/sheet"

var sheetDefaultScores = map[Ability]int{STR: 15, DEX: 14, CON: 13, INT: 12, WIS: 10, CHA: 8}

const sheetDefaultBackground = "background:acolyte"

// sheetBuild maps a setup to a Build: the setup's fields and the defaults, nothing else.
func sheetBuild(s scenariotest.Setup) Build {
	b := Build{
		BaseScores: maps.Clone(sheetDefaultScores), Background: sheetDefaultBackground,
		Race: s.Race, Subrace: s.Subrace, Armor: s.Armor, Shield: s.Shield,
		Weapons: s.Weapons, Feats: s.Feats,
		SkillProficiencies: s.Choices.Skills, Expertise: s.Choices.Expertise,
		Cantrips: s.Choices.Cantrips, SpellsKnown: s.Choices.SpellsKnown, SpellsPrepared: s.Choices.SpellsPrepared,
		FeatureChoices: sheetFeatureChoices(s.Choices),
	}
	if s.Background != "" {
		b.Background = s.Background
	}
	if s.Scores != nil {
		b.BaseScores = map[Ability]int{}
		for k, v := range s.Scores {
			b.BaseScores[Ability(k)] = v
		}
	}
	if s.Choices.AbilityBonuses != nil {
		b.ExtraAbilityBonuses = map[Ability]int{}
		for k, v := range s.Choices.AbilityBonuses {
			b.ExtraAbilityBonuses[Ability(k)] = v
		}
	}
	for _, c := range s.Classes {
		b.Classes = append(b.Classes, ClassLevel{Class: c.Class, Subclass: c.Subclass, Level: c.Level})
	}
	for _, m := range s.WeaponMarks {
		b.WeaponMarks = append(b.WeaponMarks, WeaponMark{Weapon: m.Weapon, Silvered: m.Silvered, Adamantine: m.Adamantine, Magical: m.Magical})
	}
	for _, i := range s.ItemBonuses {
		b.ItemBonuses = append(b.ItemBonuses, ItemBonus{Key: i.Key, Bonus: i.Bonus})
	}
	for _, m := range s.MagicItems {
		b.MagicItems = append(b.MagicItems, SheetMagicItem{Key: m.Key, Attuned: m.Attuned})
	}
	return b
}

// sheetFeatureChoices are the option picks, then "<owner>#language=<key>" and "<owner>#tool=<key>" picks.
func sheetFeatureChoices(c scenariotest.Choices) []string {
	out := slices.Clone(c.Features)
	for _, kind := range []struct {
		suffix string
		picks  map[string][]string
	}{{"#language=", c.Languages}, {"#tool=", c.Tools}} {
		owners := make([]string, 0, len(kind.picks))
		for o := range kind.picks {
			owners = append(owners, o)
		}
		sort.Strings(owners)
		for _, o := range owners {
			for _, p := range kind.picks[o] {
				out = append(out, o+kind.suffix+p)
			}
		}
	}
	return out
}

// sheetSide derives one side of a scenario and snapshots every read.
func sheetSide(c *Content, s scenariotest.Setup) shSnap {
	b := sheetBuild(s)
	return shSnapshot(c, b, Derive(b, c), s.LevelUpTo)
}

// sheetProof says what proves the row: its contrast, and whether taking the row's effects out of the content
// moves a read of the case. A derive that panics without them counts as no read moved.
func sheetProof(c *Content, row string, s scenariotest.Setup, with shSnap) string {
	moved, err := sheetMovedWithout(c.WithoutEffectsOf(row), s, with)
	if err != nil || len(moved) == 0 {
		return "proof: contrast alone"
	}
	return "proof: contrast and removal (moved: " + strings.Join(moved, ", ") + ")"
}

func sheetMovedWithout(bare *Content, s scenariotest.Setup, with shSnap) (moved []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("derive without the row's effects: %v", r)
		}
	}()
	set := map[string]bool{}
	for _, id := range shDifferent(with, sheetSide(bare, s)) {
		read, _, _ := strings.Cut(id, "/")
		set[read] = true
	}
	for r := range set {
		moved = append(moved, r)
	}
	sort.Strings(moved)
	return moved, nil
}

// sheetCaseProblems runs one scenario and returns what fails.
func sheetCaseProblems(c *Content, s scenariotest.Scenario) (problems []string, with shSnap) {
	with, without := sheetSide(c, s.Setup), sheetSide(c, s.Contrast)
	covered := map[string]bool{}
	for _, e := range s.Expect {
		fails, ids := shCheck(e, with, without)
		problems = append(problems, fails...)
		for _, id := range ids {
			covered[id] = true
		}
	}
	for _, id := range shDifferent(with, without) {
		if !covered[id] {
			problems = append(problems, shUncovered(id, with, without))
		}
	}
	return problems, with
}

func sheetLoad(t *testing.T) []scenariotest.File {
	t.Helper()
	files, err := scenariotest.Load(sheetScenarioDir)
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestSheetScenarios(t *testing.T) {
	c := loadForTest(t)
	for _, f := range sheetLoad(t) {
		for _, s := range f.Scenarios {
			t.Run(s.Name, func(t *testing.T) {
				if err := shValidate(s.Expect); err != nil {
					t.Fatal(err)
				}
				problems, with := sheetCaseProblems(c, s)
				for _, p := range problems {
					t.Error(p)
				}
				t.Logf("row %s: %s", f.Row, sheetProof(c, f.Row, s.Setup, with))
			})
		}
	}
}

// TestSheetScenarioRunnerSeesADifference checks the runner itself: a contrast that changes a read nobody
// expects fails the case, and an expect that does not hold fails it.
func TestSheetScenarioRunnerSeesADifference(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	base := scenariotest.Setup{Classes: []scenariotest.Class{{Class: "class:fighter", Level: 1}}, Race: "race:human"}
	other := base
	other.Race = "race:dwarf"
	d := func(v float64) *float64 { return &v }
	cases := map[string]scenariotest.Scenario{
		"unexpected difference": {Setup: base, Contrast: other},
		"wrong delta":           {Setup: base, Contrast: other, Expect: []scenariotest.Expect{{Read: "speed", Kind: "walk", Delta: d(99)}}},
	}
	for name, s := range cases {
		if got, _ := sheetCaseProblems(c, s); len(got) == 0 {
			t.Errorf("%s: the runner passed it", name)
		}
	}
	same := scenariotest.Scenario{Setup: base, Contrast: base, Same: true}
	if got, _ := sheetCaseProblems(c, same); len(got) != 0 {
		t.Errorf("same: %v", got)
	}
}
