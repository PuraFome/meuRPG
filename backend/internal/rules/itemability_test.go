package rules

import (
	"errors"
	"maps"
	"slices"
	"testing"
)

// The part of an ability score that a magic item gives comes after the character's own score:
// the 20 of an increase (SRD 5.1, Ability Score Improvement) is about the own score only.

const (
	itemHalfFeat  = "feat:meio-talento" + tableSuffix
	itemFixedFeat = "feat:braco-forte" + tableSuffix
	itemCapFeat   = "feat:sangue-gigante" + tableSuffix
)

// itemFeats is a table with a feat that lets the player choose Strength or Dexterity, one that
// raises Strength, and one whose feature raises Strength with 24 as its limit.
func itemFeats(t *testing.T) *Content {
	t.Helper()
	feat := func(key, name string, e Effect) TableFeat {
		return TableFeat{TableEntry: TableEntry{Key: key, NamePT: name}, DescPT: []string{"x"}, Effects: []Effect{e}}
	}
	return withOverlay(t, Overlay{Revision: 1, Feats: []TableFeat{
		feat(itemHalfFeat, "Meio talento", Effect{Type: "ability_increase", Count: 1, From: []string{"str", "dex"}, Value: "1"}),
		feat(itemFixedFeat, "Braço forte", Effect{Type: "ability_increase", Count: 1, From: []string{"str"}, Value: "1"}),
		feat(itemCapFeat, "Sangue de gigante", Effect{Type: "modifier", Target: "score.str", Mode: "add", Value: "4", Cap: 24}),
	}})
}

// itemFighter is a Fighter 3 whose race (lightfoot halfling) gives no Strength, so str is the
// own score of Strength.
func itemFighter(str int) Build {
	b := torenLevelUp()
	b.Race, b.Subrace = "race:halfling", "subrace:lightfoot-halfling"
	b.BaseScores[STR] = str
	return b
}

// withItem is b with part given to Strength by an item.
func withItem(t *testing.T, b Build, part int) Build {
	t.Helper()
	setItemPart(t, &b, map[Ability]int{STR: part})
	return b
}

// takeLevel takes the fighter's next level with ch and checks it.
func takeLevel(t *testing.T, c *Content, before Build, ch LevelUpChoices) (Build, error) {
	t.Helper()
	ch.Class, ch.HitPoints = "class:fighter", LevelUpHitPoints{Average: true}
	after := mustApply(t, c, before, ch)
	return after, CheckLevelUpOf(before, after, ch, c)
}

func wantStrength(t *testing.T, c *Content, b Build, own, score int) {
	t.Helper()
	s := abilityOf(Derive(b, c), STR)
	gotOwn, gotItem := ownAndItem(t, s)
	if gotOwn != own || gotItem != score-own || s.Score != score {
		t.Errorf("Strength = own %d + item %d = %d, want own %d, score %d", gotOwn, gotItem, s.Score, own, score)
	}
}

func TestAnItemsPartDoesNotCountAgainstTheCeilingOfAnIncrease(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	t.Run("own 15 with an item of 4", func(t *testing.T) {
		t.Parallel()
		after, err := takeLevel(t, c, withItem(t, itemFighter(15), 4), LevelUpChoices{AbilityIncrease: map[Ability]int{STR: 2}})
		if err != nil {
			t.Fatalf("+2 Strength on an own score of 15: %v", err)
		}
		wantStrength(t, c, after, 17, 21)
		if got := itemPart(t, after); got[STR] != 4 {
			t.Errorf("after the level the item's part is %v, want Strength 4", got)
		}
	})
	// Guard: an own score of 19 takes +1 and no more.
	t.Run("own 19 without an item", func(t *testing.T) {
		t.Parallel()
		_, err := takeLevel(t, c, itemFighter(19), LevelUpChoices{AbilityIncrease: map[Ability]int{STR: 2}})
		wantRefusal(t, err, LevelUpReasonAbilityAbove20, "full.extra_ability_bonuses.strength")
		if _, err := takeLevel(t, c, itemFighter(19), LevelUpChoices{AbilityIncrease: map[Ability]int{STR: 1, DEX: 1}}); err != nil {
			t.Errorf("+1 Strength and +1 Dexterity: %v", err)
		}
	})
}

func TestAFeatThatRaisesAScoreIgnoresTheItemsPart(t *testing.T) {
	t.Parallel()
	c := itemFeats(t)
	for name, increase := range map[string]map[Ability]int{
		"filled by the server": nil,
		"sent":                 {STR: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			after, err := takeLevel(t, c, withItem(t, itemFighter(16), 4), LevelUpChoices{Feat: itemFixedFeat, AbilityIncrease: increase})
			if err != nil {
				t.Fatalf("the feat's +1 on an own score of 16: %v", err)
			}
			wantStrength(t, c, after, 17, 21)
		})
	}
}

func TestTheFeatOfferCapsAnAbilityByItsOwnScore(t *testing.T) {
	t.Parallel()
	c := itemFeats(t)
	capped := func(b Build) bool {
		offer, err := LevelUpOptions(b, "class:fighter", c)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(featOption(t, offer.Feats, itemHalfFeat).Capped, STR)
	}
	raise := LevelUpChoices{Feat: itemHalfFeat, AbilityIncrease: map[Ability]int{STR: 1}}
	t.Run("an item lifts the score to 20", func(t *testing.T) {
		t.Parallel()
		b := withItem(t, itemFighter(16), 4)
		if capped(b) {
			t.Error("Strength is capped with an own score of 16")
		}
		if _, err := takeLevel(t, c, b, raise); err != nil {
			t.Errorf("raising Strength with an own score of 16: %v", err)
		}
	})
	// Guard.
	t.Run("the own score is 20", func(t *testing.T) {
		t.Parallel()
		if !capped(itemFighter(20)) {
			t.Error("Strength is not capped with an own score of 20")
		}
		_, err := takeLevel(t, c, itemFighter(20), raise)
		wantRefusal(t, err, LevelUpReasonAbilityAbove20, "full.extra_ability_bonuses.strength")
	})
}

func TestALevelUpCannotChangeTheItemsPart(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for name, part := range map[string]int{"raised": 6, "lowered": 2, "removed": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			before := withItem(t, itemFighter(15), 4)
			after, err := takeLevel(t, c, before, LevelUpChoices{AbilityIncrease: map[Ability]int{DEX: 2}})
			if err != nil {
				t.Fatalf("the level that does not touch the item: %v", err)
			}
			changed := maps.Clone(itemPart(t, after))
			changed[STR] = part
			setItemPart(t, &after, changed)
			wantRefusal(t, CheckLevelUp(before, after, c), LevelUpReasonLocked, "full.item_ability_bonuses.strength")
		})
	}
}

func TestAnItemsBonusMovedToItsPlaceFreesTheIncrease(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	up := LevelUpChoices{AbilityIncrease: map[Ability]int{STR: 2}}
	// Guard: written in the manual bonus it is part of the own score, 19.
	manual := itemFighter(15)
	manual.ExtraAbilityBonuses = map[Ability]int{STR: 4}
	if got := abilityOf(Derive(manual, c), STR).Score; got != 19 {
		t.Fatalf("Strength = %d, want 19", got)
	}
	_, err := takeLevel(t, c, manual, up)
	wantRefusal(t, err, LevelUpReasonAbilityAbove20, "full.extra_ability_bonuses.strength")

	moved := withItem(t, itemFighter(15), 4)
	wantStrength(t, c, moved, 15, 19)
	after, err := takeLevel(t, c, moved, up)
	if err != nil {
		t.Fatalf("+2 Strength with the bonus in the item's place: %v", err)
	}
	wantStrength(t, c, after, 17, 21)
}

// A feature that lifts the ceiling of a score (up to 24 here) lifts it for the increase and
// for a feat. The own score is 17 + 4 = 21.
func TestAFeatureThatLiftsTheCeilingLiftsItForTheIncreaseAndTheFeat(t *testing.T) {
	t.Parallel()
	c := itemFeats(t)
	lifted := func() Build {
		b := itemFighter(17)
		b.Feats = []string{itemCapFeat}
		return b
	}
	offer, err := LevelUpOptions(lifted(), "class:fighter", c)
	if err != nil {
		t.Fatal(err)
	}
	if capped := featOption(t, offer.Feats, itemHalfFeat).Capped; slices.Contains(capped, STR) {
		t.Errorf("capped = %v, want Strength open below 24", capped)
	}
	for name, tc := range map[string]struct {
		ch   LevelUpChoices
		want int
	}{
		"the increase":      {LevelUpChoices{AbilityIncrease: map[Ability]int{STR: 2}}, 23},
		"a feat of choice":  {LevelUpChoices{Feat: itemHalfFeat, AbilityIncrease: map[Ability]int{STR: 1}}, 22},
		"a feat that fills": {LevelUpChoices{Feat: itemFixedFeat}, 22},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			after, err := takeLevel(t, c, lifted(), tc.ch)
			if err != nil {
				t.Fatalf("below the ceiling of 24: %v", err)
			}
			if got := abilityOf(Derive(after, c), STR).Score; got != tc.want {
				t.Errorf("Strength = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestTheItemsPartIsFromMinusTenToTen(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for name, tc := range map[string]struct {
		part int
		ok   bool
	}{"-11": {-11, false}, "-10": {-10, true}, "10": {10, true}, "11": {11, false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := Validate(withItem(t, itemFighter(15), tc.part), c)
			ve, refused := errors.AsType[*ValidationError](err)
			switch {
			case tc.ok && err != nil:
				t.Errorf("Validate() = %v, want none", err)
			case !tc.ok && (!refused || ve.Field != "full.item_ability_bonuses.strength"):
				t.Errorf("Validate() = %v, want full.item_ability_bonuses.strength refused", err)
			}
		})
	}
}

// A sheet that placed a race's "bonuses to your choice" in the manual bonuses keeps them in
// the place of the picks; an item's part never stands for them.
func TestAnItemsPartDoesNotAnswerARacesOpenBonuses(t *testing.T) {
	t.Parallel()
	race, _, _ := tableMisc() // +2 and +1 to place
	c := withOverlay(t, Overlay{Revision: 1, Races: []TableRace{race}})
	b := choiceBuild(race.Key, "", ClassLevel{Class: "class:fighter", Level: 1})
	asks := func(b Build) bool {
		return slices.ContainsFunc(Derive(b, c).Issues, func(i Issue) bool { return i.Code == IssueRaceBonus })
	}
	placed := map[Ability]int{STR: 2, DEX: 1}
	// Guard: the manual bonuses answer them.
	manual := b
	manual.ExtraAbilityBonuses = placed
	if asks(manual) {
		t.Error("with the bonuses placed by hand the sheet still asks for them")
	}
	setItemPart(t, &b, placed)
	if !asks(b) {
		t.Error("with the same numbers in the item's place the sheet does not ask for the race's bonuses")
	}
}

// The half-elf's reminder of its two +1 is silenced by a manual bonus, not by an item's part.
func TestAnItemsPartDoesNotSilenceTheHalfElfsReminder(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := choiceBuild("race:half-elf", "", ClassLevel{Class: "class:fighter", Level: 1})
	reminds := func(b Build) bool {
		return slices.ContainsFunc(Derive(b, c).Hints, func(h Hint) bool { return h.Source == "race:half-elf" && h.Mode == "note" })
	}
	if !reminds(b) {
		t.Fatal("a half-elf with nothing picked is not reminded")
	}
	setItemPart(t, &b, map[Ability]int{STR: 1, DEX: 1})
	if !reminds(b) {
		t.Error("an item's part silences the reminder")
	}
	if got := choiceOf(t, c.Choices(b), AbilityChoiceKey("race:half-elf")).Missing(); got != 2 {
		t.Errorf("%d picks are open, want 2", got)
	}
}
