package rules

import (
	"maps"
	"testing"
)

// The lines a trait of the stat block lets a creature make as its bonus action (#1749), over every SRD creature: the
// trait and the line. A new creature or a new wording shows up here.
func TestTheTraitsThatGiveABonusActionAttackAreFrozen(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	got := map[string]string{}
	for key := range c.c.monsters {
		d, ok := c.MonsterDerived(key)
		if !ok {
			t.Fatalf("%s: no creature", key)
		}
		for _, a := range d.Attacks {
			if a.BonusTrait {
				got[a.Key] = bonusTraitOf(c.c.monsters[key], a.Name)
			}
		}
	}
	want := map[string]string{
		"monster:elephant#stomp":           "Trampling Charge",
		"monster:giant-hyena#bite":         "Rampage",
		"monster:gnoll#bite":               "Rampage",
		"monster:gorgon#hooves":            "Trampling Charge",
		"monster:lion#bite":                "Pounce",
		"monster:mammoth#stomp":            "Trampling Charge",
		"monster:panther#bite":             "Pounce",
		"monster:saber-toothed-tiger#bite": "Pounce",
		"monster:tiger#bite":               "Pounce",
		"monster:triceratops#stomp":        "Trampling Charge",
		"monster:warhorse#hooves":          "Trampling Charge",
		"monster:weretiger-hybrid#bite":    "Pounce",
		"monster:weretiger-tiger#bite":     "Pounce",
	}
	if !maps.Equal(got, want) {
		t.Errorf("the lines a trait gives as a bonus action = %v, want %v", got, want)
	}
}
