package rules

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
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

// sheetFeatureChoices are the option picks, then the language and tool picks, written as the engine reads them.
func sheetFeatureChoices(c scenariotest.Choices) []string {
	out := slices.Clone(c.Features)
	for _, kind := range []struct {
		key   func(string) string
		picks map[string][]string
	}{{LanguagePickKey, c.Languages}, {ToolPickKey, c.Tools}} {
		owners := make([]string, 0, len(kind.picks))
		for o := range kind.picks {
			owners = append(owners, o)
		}
		sort.Strings(owners)
		for _, o := range owners {
			for _, p := range kind.picks[o] {
				out = append(out, ScopedChoice(kind.key(o), p))
			}
		}
	}
	return out
}

// sheetSide derives one side of a scenario and snapshots every read.
func sheetSide(c *Content, s scenariotest.Setup, levelUpTo string) shSnap {
	b := sheetBuild(s)
	return shSnapshot(c, b, Derive(b, c), levelUpTo)
}

// sheetProof lists the reads of the case that move when the row's effects are taken out of the content. A
// derive that panics without them counts as no read moved.
func sheetProof(c *Content, row string, s scenariotest.Setup, with shSnap) []string {
	moved, err := sheetMovedWithout(c.WithoutEffectsOf(row), s, with)
	if err != nil {
		return nil
	}
	return moved
}

// sheetProofText says what proves a row: its contrast, and the reads the removal of its effects moved.
func sheetProofText(moved map[string]bool) string {
	if len(moved) == 0 {
		return "proof: contrast alone"
	}
	reads := slices.Sorted(maps.Keys(moved))
	return "proof: contrast and removal (moved: " + strings.Join(reads, ", ") + ")"
}

func sheetMovedWithout(bare *Content, s scenariotest.Setup, with shSnap) (moved []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("derive without the row's effects: %v", r)
		}
	}()
	return shMovedReads(with, sheetSide(bare, s, s.LevelUpTo)), nil
}

// shMovedReads names the reads that differ between the sides, sorted, once each. When the level-up fails on
// either side, its reads are not compared: no level-up read counts as moved.
func shMovedReads(with, bare shSnap) []string {
	_, withFailed := with["level_up/error"]
	_, bareFailed := bare["level_up/error"]
	set := map[string]bool{}
	for _, id := range shDifferent(with, bare) {
		read, _, _ := strings.Cut(id, "/")
		if read == "level_up" && (withFailed || bareFailed) {
			continue
		}
		set[read] = true
	}
	return slices.Sorted(maps.Keys(set))
}

// shNormalize drops what a Build holds but says nothing (an ability bonus of 0), sorts what Derive reads as a set (the
// weapons, skills, expertise, cantrips and prepared spells, the marks by weapon and the bonuses by key; only the path of
// an issue holds an index) and empties the lists and maps that hold nothing, so that no list and an empty one are
// equal. It runs after Validate, which refuses the rest: a mark with no flag, a bonus of 0, a mark or a bonus on
// gear the sheet does not list, and any repeated key, so the sorts need no stability. The feats are not sorted: the SRD
// has one feat, so no valid sheet lists two. These stay in the order of the sheet, because Derive reads the order: the
// classes, the feature choices (a pick cap reads them in order), the magic items (the order reaches Derive through
// activeItemKeys, which adds the items' effects in the order of the sheet) and the known spells (addKnown spends a
// Magical Secret on each off-list spell it meets, even one a trait grants, so a tiefling bard 10 who lists
// spell:darkness first is refused a spell that one who lists it last is not).
func shNormalize(b Build) Build {
	b.ExtraAbilityBonuses = maps.Clone(b.ExtraAbilityBonuses)
	maps.DeleteFunc(b.ExtraAbilityBonuses, func(_ Ability, n int) bool { return n == 0 })
	b.WeaponMarks = slices.SortedFunc(slices.Values(b.WeaponMarks), func(x, y WeaponMark) int { return cmp.Compare(x.Weapon, y.Weapon) })
	b.ItemBonuses = slices.SortedFunc(slices.Values(b.ItemBonuses), func(x, y ItemBonus) int { return cmp.Compare(x.Key, y.Key) })
	for _, list := range []*[]string{&b.Weapons, &b.SkillProficiencies, &b.Expertise, &b.Cantrips, &b.SpellsPrepared} {
		*list = slices.Sorted(slices.Values(*list))
	}
	v := reflect.ValueOf(&b).Elem()
	for i := range v.NumField() {
		f := v.Field(i)
		if (f.Kind() == reflect.Slice || f.Kind() == reflect.Map) && f.Len() == 0 && f.CanSet() {
			f.SetZero()
		}
	}
	return b
}

// sheetSameCharacter says whether two setups build one character with one level-up target: the contrast
// would then change nothing (a field written out at its default, say).
func sheetSameCharacter(with, without scenariotest.Setup, levelUp, contrastUp string) bool {
	return levelUp == contrastUp && reflect.DeepEqual(shNormalize(sheetBuild(with)), shNormalize(sheetBuild(without)))
}

// shCompare checks the expects against both sides: a read the runner does not know is an error, every expect
// must hold, and any difference no expect covers fails.
func shCompare(expect []scenariotest.Expect, with, without shSnap) []string {
	if err := shValidate(expect); err != nil {
		return []string{err.Error()}
	}
	var problems []string
	covered := map[string]bool{}
	for _, e := range expect {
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
	return problems
}

// sheetRefused says why Validate refuses the build of one side, or "" when it accepts it.
func sheetRefused(c *Content, side string, s scenariotest.Setup) string {
	if err := Validate(sheetBuild(s), c); err != nil {
		return fmt.Sprintf("the %s is refused by Validate: %v", side, err)
	}
	return ""
}

// sheetCaseProblems runs one scenario and returns what fails. Each side's build must pass Validate first, as a sheet
// that is saved does. The level-up reads are taken only when the case names a class to level up to; the contrast then
// reads its own, and none when it has none.
func sheetCaseProblems(c *Content, s scenariotest.Scenario) (problems []string, with shSnap) {
	levelUp, contrastUp := s.Setup.LevelUpTo, s.Contrast.LevelUpTo
	if levelUp == "" {
		contrastUp = ""
	}
	for side, setup := range map[string]scenariotest.Setup{"case": s.Setup, "contrast": s.Contrast} {
		if p := sheetRefused(c, side, setup); p != "" {
			problems = append(problems, p)
		}
	}
	if len(problems) > 0 {
		slices.Sort(problems)
		return problems, sheetSide(c, s.Setup, levelUp)
	}
	if sheetSameCharacter(s.Setup, s.Contrast, levelUp, contrastUp) {
		return []string{"the contrast builds the same character as the case: it changes no field the runner reads"}, sheetSide(c, s.Setup, levelUp)
	}
	with, without := sheetSide(c, s.Setup, levelUp), sheetSide(c, s.Contrast, contrastUp)
	problems = append(shVocabulary(c, s.Expect), shCompare(s.Expect, with, without)...)
	if e, failed := with["level_up/error"]; failed {
		problems = append(problems, fmt.Sprintf("level up to %s failed in the case: %v", levelUp, e.Val))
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
		moved := map[string]bool{}
		for _, s := range f.Scenarios {
			t.Run(s.Name, func(t *testing.T) {
				problems, with := sheetCaseProblems(c, s)
				for _, p := range problems {
					t.Error(p)
				}
				for _, r := range sheetProof(c, f.Row, s.Setup, with) {
					moved[r] = true
				}
			})
		}
		t.Logf("row %s: %s", f.Row, sheetProofText(moved))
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
	cases := map[string]scenariotest.Scenario{
		"unexpected difference": {Setup: base, Contrast: other},
		"wrong delta":           {Setup: base, Contrast: other, Expect: []scenariotest.Expect{{Read: "speed", Kind: "walk", Delta: shNum(99)}}},
	}
	for name, s := range cases {
		if got, _ := sheetCaseProblems(c, s); len(got) == 0 {
			t.Errorf("%s: the runner passed it", name)
		}
	}
	// A silvered mark on a carried weapon builds another character and changes no read.
	armed := base
	armed.Weapons = []string{"equipment:dagger"}
	quiet := armed
	quiet.WeaponMarks = []scenariotest.WeaponMark{{Weapon: "equipment:dagger", Silvered: true}}
	same := scenariotest.Scenario{Setup: armed, Contrast: quiet, Same: true}
	if got, _ := sheetCaseProblems(c, same); len(got) != 0 {
		t.Errorf("same: %v", got)
	}
}
