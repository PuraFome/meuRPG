package rules

import (
	"slices"
	"strings"
	"testing"
)

// SRD 5.1, Bard, Ranger, Sorcerer and Warlock, "Spellcasting" (Pact Magic): at a level of the
// class one known spell may be replaced by another of its list, of a level it has slots for.

// casterAt is a complete character of one class at a level, with every score at 14.
func casterAt(t *testing.T, c *Content, class, sub string, level int) Build {
	t.Helper()
	b := sweepBase(t, c, class, sub)
	b.BaseScores = map[Ability]int{STR: 14, DEX: 14, CON: 14, INT: 14, WIS: 14, CHA: 14}
	return sweepUp(t, c, b, class, sub, level)
}

// takeAs takes the next level of the class with a known spell given up for one of `in`, the
// level's own new spells being the first of `in`.
func takeAs(t *testing.T, c *Content, b Build, class, out string, in ...string) (LevelUpChoices, Build) {
	t.Helper()
	ch := satisfy(t, c, b, class, "")
	ch.Spells = in
	setSwapKnownSpell(t, &ch, out)
	return ch, mustApply(t, c, b, ch)
}

// sorcererFour is a sorcerer 4 that knows Burning Hands and not Scorching Ray.
func sorcererFour(t *testing.T, c *Content) Build {
	t.Helper()
	b := casterAt(t, c, "class:sorcerer", "subclass:draconic", 4)
	b.SpellsKnown = []string{"spell:burning-hands", "spell:magic-missile", "spell:shield", "spell:mage-armor", "spell:misty-step"}
	return b
}

func TestASorcererReplacesOneKnownSpellAtALevel(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := sorcererFour(t, c)
	ch, after := takeAs(t, c, b, "class:sorcerer", "spell:burning-hands", "spell:fly", "spell:scorching-ray")
	if err := CheckLevelUpOf(b, after, ch, c); err != nil {
		t.Fatalf("one spell replaced: %v", err)
	}
	if slices.Contains(after.SpellsKnown, "spell:burning-hands") || !slices.Contains(after.SpellsKnown, "spell:scorching-ray") || !slices.Contains(after.SpellsKnown, "spell:fly") {
		t.Errorf("known after the level = %v", after.SpellsKnown)
	}
	two := after.clone()
	two.SpellsKnown = append(slices.DeleteFunc(two.SpellsKnown, func(k string) bool { return k == "spell:magic-missile" }), "spell:shatter")
	wantRefusal(t, CheckLevelUpOf(b, two, ch, c), LevelUpReasonSpells, "full.known_spell_keys")

	for name, tc := range map[string]struct{ out, in string }{
		"a level with no slots": {"spell:burning-hands", "spell:dimension-door"},
		"none in":               {"spell:burning-hands", ""},
		"the same one":          {"spell:burning-hands", "spell:burning-hands"},
		"a spell not known":     {"spell:sleep", "spell:scorching-ray"},
		"a cantrip given up":    {b.Cantrips[0], "spell:scorching-ray"},
		"a cantrip taken":       {"spell:burning-hands", "spell:acid-splash"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := []string{"spell:fly"}
			if tc.in != "" {
				in = append(in, tc.in)
			}
			ch, after := takeAs(t, c, b, "class:sorcerer", tc.out, in...)
			if err := CheckLevelUpOf(b, after, ch, c); err == nil {
				t.Errorf("accepted: known %v, cantrips %v", after.SpellsKnown, after.Cantrips)
			}
		})
	}
}

// swapPool is the class's list (with the patron's) up to a spell level, without the known ones.
func swapPool(c *Content, b Build, class string, maxLevel int) []string {
	patron := patronOf(b, class, c.c)
	var out []string
	for _, k := range sortedKeys(c.c.spells) {
		if s := c.c.spells[k]; s.Level >= 1 && s.Level <= maxLevel && !c.c.offList(k, class, patron) && !slices.Contains(b.SpellsKnown, k) {
			out = append(out, k)
		}
	}
	return out
}

func wantSameSpells(t *testing.T, what string, got []NamedKey, want []string) {
	t.Helper()
	have := slices.Sorted(slices.Values(namedKeys(got)))
	if !slices.Equal(have, slices.Sorted(slices.Values(want))) {
		t.Errorf("%s = %v, want %v", what, have, want)
	}
}

func TestTheOfferListsTheKnownSpellSwap(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for class, sub := range map[string]string{
		"class:bard": "subclass:lore", "class:ranger": "subclass:hunter",
		"class:sorcerer": "subclass:draconic", "class:warlock": "subclass:fiend",
	} {
		t.Run(class, func(t *testing.T) {
			t.Parallel()
			b := casterAt(t, c, class, sub, 4)
			o := mustOffer(t, c, b, class)
			swap := knownSpellSwapOf(t, o)
			wantSameSpells(t, "picks", swap.Picks, b.SpellsKnown)
			// A bard's Magical Secrets are no part of the swap: the pool is the class's own list.
			wantSameSpells(t, "pool", swap.Pool, swapPool(c, b, class, o.MaxSpellLevel))
		})
	}
}

func TestTheOfferHasNoKnownSpellSwapWithoutKnownSpells(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	cases := map[string]struct {
		from, sub string
		level     int
		to        string
	}{
		"a wizard":               {"class:wizard", "subclass:evocation", 4, "class:wizard"},
		"a cleric":               {"class:cleric", "subclass:life", 4, "class:cleric"},
		"a new class at level 1": {"class:fighter", "subclass:champion", 4, "class:sorcerer"},
		"a ranger going to 2":    {"class:ranger", "subclass:hunter", 1, "class:ranger"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := mustOffer(t, c, casterAt(t, c, tc.from, tc.sub, tc.level), tc.to)
			if swap := knownSpellSwapOf(t, o); len(swap.Picks) != 0 || len(swap.Pool) != 0 {
				t.Errorf("swap = %d picks, %d in the pool, want none", len(swap.Picks), len(swap.Pool))
			}
		})
	}
}

// The spells a feature or the race gives are not spells the class knows.
func TestTheSwapOffersOnlyTheSpellsTheClassLearned(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	cases := map[string]struct {
		class string
		build func(t *testing.T) Build
	}{
		"the Tome's cantrips and the Book's rituals": {"class:warlock", func(t *testing.T) Build {
			t.Helper()
			b := aBookWarlock(t, c)
			b.FeatureChoices = append(b.FeatureChoices, ScopedChoice(bookKey, "spell:detect-magic"), ScopedChoice(bookKey, "spell:find-familiar"))
			return b
		}},
		"a Mystic Arcanum": {"class:warlock", func(t *testing.T) Build {
			t.Helper()
			return casterAt(t, c, "class:warlock", "subclass:fiend", 11)
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := tc.build(t)
			if !slices.ContainsFunc(Derive(b, c).Spells, func(s CharacterSpell) bool {
				return !slices.Contains(b.SpellsKnown, s.Spell.Key) && !slices.Contains(b.Cantrips, s.Spell.Key)
			}) {
				t.Fatal("the sheet has no spell besides the ones it learned")
			}
			wantSameSpells(t, "picks", knownSpellSwapOf(t, mustOffer(t, c, b, tc.class)).Picks, b.SpellsKnown)
		})
	}
}

func TestTheSwapOffersNoSpellASubclassGives(t *testing.T) {
	t.Parallel()
	c, class := expandedContent(t, false)
	b := sweepUp(t, c, sweepBase(t, c, class, ""), class, expandedSub, 4)
	if _, on := sheetHas(Derive(b, c), "spell:bless"); !on {
		t.Fatal("the subclass gives no Bless")
	}
	wantSameSpells(t, "picks", knownSpellSwapOf(t, mustOffer(t, c, b, class)).Picks, b.SpellsKnown)
}

// offListKnown is a spell of the sheet that is not on the class's list.
func offListKnown(t *testing.T, c *Content, b Build, class string) string {
	t.Helper()
	i := slices.IndexFunc(b.SpellsKnown, func(k string) bool { return c.c.offList(k, class, "") })
	if i < 0 {
		t.Fatalf("no spell off the list of %s in %v", class, b.SpellsKnown)
	}
	return b.SpellsKnown[i]
}

func TestTheSwapDoesNotAddToTheBardsSecrets(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	nine := casterAt(t, c, "class:bard", "subclass:lore", 9)
	level10 := satisfy(t, c, nine, "class:bard", "")
	ten := mustApply(t, c, nine, level10)
	onList := func(b Build) string {
		return b.SpellsKnown[slices.IndexFunc(b.SpellsKnown, func(k string) bool { return !c.c.offList(k, "class:bard", "") })]
	}
	other := func(b Build, news []string, offList bool) string {
		have := slices.Concat(b.SpellsKnown, news)
		return pickSpells(c, "class:bard", 1, 5, have, 1, offList)[len(have)]
	}
	for name, tc := range map[string]struct {
		before  Build
		out     func() string
		offList bool
		refused bool
	}{
		"at 10, one of the list in":        {nine, func() string { return onList(nine) }, false, false},
		"at 10, a third from another list": {nine, func() string { return onList(nine) }, true, true},
		"at 11, an off list one given up":  {ten, func() string { return offListKnown(t, c, ten, "class:bard") }, false, false},
		"at 11, another list's one taken":  {ten, func() string { return onList(ten) }, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			news := satisfy(t, c, tc.before, "class:bard", "").Spells
			ch, after := takeAs(t, c, tc.before, "class:bard", tc.out(), append(slices.Clone(news), other(tc.before, news, tc.offList))...)
			err := CheckLevelUpOf(tc.before, after, ch, c)
			if tc.refused {
				wantRefusal(t, err, LevelUpReasonSpells, "full.known_spell_keys")
			} else if err != nil {
				t.Errorf("CheckLevelUpOf() = %v", err)
			}
		})
	}
}

// withSecondClass is b with a first level of another class.
func withSecondClass(t *testing.T, c *Content, b Build, class string) Build {
	t.Helper()
	sub := ""
	if c.c.classes[class].SubclassLevel == 1 {
		sub = c.c.classes[class].Subclasses[0]
	}
	return mustApply(t, c, b, satisfy(t, c, b, class, sub))
}

// In a multiclass sheet only the spells of the class's own list may go: not a cleric's
// prepared spell, nor a wizard's spell of the book.
func TestTheSwapOfAMulticlassSheetOffersTheClasssOwnSpells(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	cases := map[string]struct {
		class, sub, second, other string
	}{
		"a cleric and sorcerer": {"class:sorcerer", "subclass:draconic", "class:cleric", "spell:cure-wounds"},
		"a bard and wizard":     {"class:bard", "subclass:lore", "class:wizard", "spell:magic-missile"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := withSecondClass(t, c, casterAt(t, c, tc.class, tc.sub, 3), tc.second)
			list := &b.SpellsKnown
			if tc.second == "class:cleric" {
				list = &b.SpellsPrepared
			}
			if !slices.Contains(*list, tc.other) {
				*list = append(*list, tc.other)
			}
			own := slices.DeleteFunc(slices.Clone(b.SpellsKnown), func(k string) bool { return c.c.offList(k, tc.class, "") })
			wantSameSpells(t, "picks", knownSpellSwapOf(t, mustOffer(t, c, b, tc.class)).Picks, own)
			news := satisfy(t, c, b, tc.class, "").Spells
			in := pickSpells(c, tc.class, 1, 2, slices.Concat(b.SpellsKnown, news), 1, false)
			ch, after := takeAs(t, c, b, tc.class, tc.other, append(slices.Clone(news), in[len(in)-1])...)
			err := CheckLevelUpOf(b, after, ch, c)
			if err == nil || !strings.Contains(err.Error(), "known_spell_keys") {
				t.Errorf("giving up %s = %v, want the spells refused", tc.other, err)
			}
		})
	}
}
