package rules

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// The attacks of the SRD with a second damage figure, as "kind dice", over the whole data (#1034). The
// shillelagh figures of the dryad and the druid are read in the text only.
var secondFigures = map[string]string{
	"monster:azer#warhammer":                    "two_hands 1d10+3",
	"monster:drider#longsword":                  "two_hands 1d10+3",
	"monster:druid#quarterstaff":                "two_hands 1d8",
	"monster:erinyes#longsword":                 "two_hands 1d10+4",
	"monster:gladiator#spear":                   "two_hands 2d8+4",
	"monster:gnoll#spear":                       "two_hands 1d8+2",
	"monster:guard#spear":                       "two_hands 1d8+1",
	"monster:half-red-dragon-veteran#longsword": "two_hands 1d10+3",
	"monster:hobgoblin#longsword":               "two_hands 1d10+1",
	"monster:merfolk#spear":                     "two_hands 1d8",
	"monster:sahuagin#spear":                    "two_hands 1d8+1",
	"monster:salamander#spear":                  "two_hands 2d8+4",
	"monster:tribal-warrior#spear":              "two_hands 1d8+1",
	"monster:veteran#longsword":                 "two_hands 1d10+3",
	"monster:werewolf-human#spear":              "two_hands 1d8+2",
	"monster:wight#longsword":                   "two_hands 1d10+2",
	"monster:swarm-of-bats#bites":               "half_hit_points 1d4",
	"monster:swarm-of-beetles#bites":            "half_hit_points 2d4",
	"monster:swarm-of-centipedes#bites":         "half_hit_points 2d4",
	"monster:swarm-of-insects#bites":            "half_hit_points 2d4",
	"monster:swarm-of-poisonous-snakes#bites":   "half_hit_points 1d6",
	"monster:swarm-of-quippers#bites":           "half_hit_points 2d6",
	"monster:swarm-of-rats#bites":               "half_hit_points 1d6",
	"monster:swarm-of-ravens#beaks":             "half_hit_points 1d6",
	"monster:swarm-of-spiders#bites":            "half_hit_points 2d4",
	"monster:swarm-of-wasps#bites":              "half_hit_points 2d4",
	"monster:bugbear#javelin":                   "thrown 1d6+2",
	"monster:duergar#war-pick":                  "enlarged 2d8+2",
	"monster:duergar#javelin":                   "enlarged 2d6+2",
	"monster:oni#glaive":                        "small_or_medium_form 1d10+4",
}

var flatAttacks = []string{
	"monster:badger#bite", "monster:bat#bite", "monster:cat#claws", "monster:crab#claw", "monster:flying-snake#bite",
	"monster:hawk#talons", "monster:homunculus#bite", "monster:lizard#bite", "monster:octopus#tentacles",
	"monster:owl#talons", "monster:poisonous-snake#bite", "monster:quipper#bite", "monster:rat#bite",
	"monster:raven#beak", "monster:scorpion#sting", "monster:spider#bite", "monster:sprite#longsword",
	"monster:sprite#shortbow", "monster:weasel#bite",
}

var noDamageAttacks = []string{
	"monster:ettercap#web", "monster:giant-spider#web", "monster:guardian-naga#spit-poison",
	"monster:lamia#intoxicating-touch", "monster:roper#tendril", "monster:rug-of-smothering#smother",
}

func TestAttackFiguresOfEverySRDMonster(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	second := map[string]string{}
	var flat, none []string
	for _, key := range sortedKeys(c.c.monsters) {
		for _, a := range c.c.monsters[key].Actions {
			f := ReadAttackFigures(a.Desc)
			actionKey := key + "#" + slugOf(a.Name)
			if f.Other != nil {
				second[actionKey] = strings.TrimSpace(f.Other.Kind + " " + f.Other.DiceText)
				if d, ok := ParseDice(f.Other.DiceText); !ok || d != f.Other.Dice {
					t.Errorf("%s: dice = %+v of %q", actionKey, f.Other.Dice, f.Other.DiceText)
				}
			}
			if f.Flat {
				flat = append(flat, actionKey)
			}
			if f.None {
				none = append(none, actionKey)
			}
			if plan, ok := c.MonsterActionPlan(actionKey); ok && plan.Attack != nil {
				if got := plan.Figures; got.Flat != f.Flat || got.None != f.None || (got.Other == nil) != (f.Other == nil) {
					t.Errorf("%s: the plan's figures = %+v, want %+v", actionKey, got, f)
				}
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(secondFigures)) {
		if second[key] != secondFigures[key] {
			t.Errorf("%s: second figure = %q, want %q", key, second[key], secondFigures[key])
		}
		delete(second, key)
	}
	if len(second) > 0 {
		t.Errorf("second figures the list does not have: %v", second)
	}
	for _, x := range []struct {
		name      string
		got, want []string
	}{{"flat", flat, flatAttacks}, {"no damage", none, noDamageAttacks}} {
		slices.Sort(x.got)
		slices.Sort(x.want)
		if !slices.Equal(x.got, x.want) {
			t.Errorf("%s = %v, want %v", x.name, x.got, x.want)
		}
	}
}
