package rules

import "testing"

// RN-24 and #1704: a player's edit of a draft is refused only when it takes the sheet further over the
// limit of placed points than the stored sheet is; an improvement that was owed and is made by hand in
// the same edit does not count.

const wizardASI1 = "feature:wizard-ability-score-improvement-1"

// limitWizard is a human wizard of the level: Strength 16 of the character's own.
func limitWizard(level int, manual map[Ability]int, itemStrength int) Build {
	b := standard("class:wizard", level)
	b.ExtraAbilityBonuses = manual
	if itemStrength > 0 {
		b.ItemAbilityScores = map[Ability]int{STR: itemStrength}
	}
	return b
}

// limitGrappler is b with the feat, taken in place of the improvement of level 4 when slot is true.
func limitGrappler(b Build, slot bool) Build {
	b.Feats = []string{"feat:grappler"}
	if slot {
		b.FeatSlots = map[string]string{"feat:grappler": wizardASI1}
	}
	return b
}

func TestRN24_AnEditGoesFurtherOverTheLimit(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	halfElf := func(manual map[Ability]int) Build {
		b := limitWizard(1, manual, 0)
		b.Race = "race:half-elf"
		return b
	}
	two := map[Ability]int{DEX: 2}
	withFeat := limitGrappler(limitWizard(4, nil, 19), false)
	cases := []struct {
		name         string
		stored, next Build
		further      bool
	}{
		{"made, then an item of the master: nothing of the points changes", limitWizard(4, two, 19), limitWizard(4, two, 19), false},
		{"owed under an item: made in the edit", limitWizard(4, nil, 19), limitWizard(4, two, 19), false},
		{"1 more by hand", limitWizard(4, two, 19), limitWizard(4, map[Ability]int{DEX: 2, CON: 1}, 19), true},
		{"a higher score of the item", limitWizard(4, two, 19), limitWizard(4, two, 20), true},
		{"level 3 with an item goes to 4 and makes the improvement", limitWizard(3, nil, 19), limitWizard(4, two, 19), false},
		{"a half-elf within the limit places a point past it", halfElf(nil), halfElf(map[Ability]int{STR: 1}), true},
		{"owed and no item: 4 by hand", limitWizard(4, nil, 0), limitWizard(4, map[Ability]int{DEX: 2, CON: 2}, 0), true},
		{"owed and no item: 2 by hand", limitWizard(4, nil, 0), limitWizard(4, two, 0), false},
		{"two owed at level 8, down to 3 with 4 by hand", limitWizard(8, nil, 0), limitWizard(3, map[Ability]int{DEX: 2, CON: 2}, 0), true},
		{"a feat takes the slot and 2 more are placed by hand", withFeat, limitGrappler(limitWizard(4, two, 19), true), true},
		{"a feat takes the slot", withFeat, limitGrappler(limitWizard(4, nil, 19), true), false},
		{"already over, a penalty", limitWizard(4, two, 19), limitWizard(4, map[Ability]int{DEX: 2, WIS: -1}, 19), false},
	}
	for _, tc := range cases {
		if got := c.GoesFurtherOverAbilityLimit(tc.stored, tc.next); got != tc.further {
			t.Errorf("%s: further = %t, want %t", tc.name, got, tc.further)
		}
	}
}
