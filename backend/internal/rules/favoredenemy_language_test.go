package rules

import (
	"slices"
	"testing"
)

// The language picked with a ranger's favored enemy is one the character speaks (SRD 5.1, Ranger, Favored Enemy:
// "you also learn one language of your choice that is spoken by your favored enemies"). The pick is stored as
// "<feature key>#language=<language key>".

var enemyFeatures = []string{"feature:favored-enemy-1-type", "feature:favored-enemy-2-types", "feature:favored-enemy-3-enemies"}

// enemyLanguages are the language picks of the ranger's enemies, in order.
func enemyLanguages(values ...string) []string {
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = ScopedChoice(LanguagePickKey(enemyFeatures[i]), v)
	}
	return out
}

func rangerOf(race, subrace string, level int, picks ...string) Build {
	return choiceBuild(race, subrace, ClassLevel{Class: "class:ranger", Level: level}, append(picks, ScopedChoice(enemyFeatures[0], "creature-type:giant"))...)
}

func countKey(keys []string, key string) int {
	n := 0
	for _, k := range keys {
		if k == key {
			n++
		}
	}
	return n
}

func TestTheFavoredEnemyLanguagesAreOnTheSheet(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	all := []string{"language:giant", "language:draconic", "language:sylvan"}
	for _, tc := range []struct {
		name    string
		level   int
		picks   []string
		want    []string
		without []string
	}{
		{"the first enemy at level 1", 1, all[:1], all[:1], nil},
		{"the second enemy at level 6, with the first", 6, all[:2], all[:2], nil},
		{"all three at level 14", 14, all, all, nil},
		{"level 13 has no third enemy", 13, all, all[:2], all[2:]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := languageKeys(Derive(rangerOf("race:human", "", tc.level, enemyLanguages(tc.picks...)...), c))
			for _, k := range tc.want {
				if countKey(got, k) != 1 {
					t.Errorf("languages = %v, want %s once", got, k)
				}
			}
			for _, k := range tc.without {
				if slices.Contains(got, k) {
					t.Errorf("languages = %v, want no %s", got, k)
				}
			}
		})
	}
}

// The "no language" row holds what must stay unchanged.
func TestAFavoredEnemyAddsItsLanguageAndNoneAddsNothing(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	before := languageKeys(Derive(rangerOf("race:human", "", 1), c))
	for _, tc := range []struct {
		name  string
		pick  string
		added []string
	}{
		{"Giant is added", "language:giant", []string{"language:giant"}},
		{"guard: no language adds nothing", LanguageNone, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := languageKeys(Derive(rangerOf("race:human", "", 1, enemyLanguages(tc.pick)...), c))
			want := slices.Concat(before, tc.added)
			slices.Sort(got)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("languages = %v, want %v", got, want)
			}
		})
	}
}

// The language of the enemy is one more: the languages the race and the background let the player pick stay open.
func TestTheFavoredEnemyLanguageLeavesTheOtherPicksOpen(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, tc := range []struct {
		name, background string
		open             int
	}{{"human and acolyte", "background:acolyte", 3}, {"human alone", "", 1}} {
		b := rangerOf("race:human", "", 1, enemyLanguages("language:giant")...)
		b.Background, b.CustomBackgroundName, b.Languages = tc.background, "Soldado", nil
		d := Derive(b, c)
		if countKey(languageKeys(d), "language:giant") != 1 || openOf(d, OpenChoiceLanguages) != tc.open {
			t.Errorf("%s: languages = %v with %d open, want Giant and %d open", tc.name, languageKeys(d), openOf(d, OpenChoiceLanguages), tc.open)
		}
	}
}

func TestAFavoredEnemyLanguageTheRaceGivesIsListedOnce(t *testing.T) {
	t.Parallel()
	got := languageKeys(Derive(rangerOf("race:elf", "subrace:high-elf", 6, enemyLanguages("language:elvish", "language:giant")...), loadForTest(t)))
	if countKey(got, "language:elvish") != 1 || countKey(got, "language:giant") != 1 {
		t.Errorf("languages = %v, want Elvish and Giant once each", got)
	}
}
