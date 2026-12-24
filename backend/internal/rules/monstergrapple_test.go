package rules

import (
	"strings"
	"testing"
)

// gripOf is what an attack's grapple says: the largest size, whether the target is restrained and how many the attack
// holds at once (#1476).
type gripOf struct {
	maxSize    string
	restrained bool
	held       int
}

// The hits of the SRD's creatures that grapple, read from the data. A change here changes what the master is warned of.
var srdGrips = map[string]gripOf{
	"ankheg#bite":                       {"Large", false, 1},
	"behir#constrict":                   {"Large", true, 1},
	"chain-devil#chain":                 {"", true, 1},
	"chuul#pincer":                      {"Large", false, 2},
	"constrictor-snake#constrict":       {"", true, 1},
	"couatl#constrict":                  {"Medium", true, 1},
	"crocodile#bite":                    {"", true, 1},
	"giant-constrictor-snake#constrict": {"", true, 1},
	"giant-crab#claw":                   {"", false, 2},
	"giant-crocodile#bite":              {"", true, 1},
	"giant-frog#bite":                   {"", true, 1},
	"giant-octopus#tentacles":           {"", true, 1},
	"giant-scorpion#claw":               {"", false, 2},
	"giant-toad#bite":                   {"", true, 1},
	"glabrezu#pincer":                   {"Medium", false, 2},
	"kraken#tentacle":                   {"", true, 10},
	"marilith#tail":                     {"Medium", true, 1},
	"octopus#tentacles":                 {"", false, 1},
	"otyugh#tentacle":                   {"Medium", true, 2},
	"remorhaz#bite":                     {"", true, 1},
	"roc#talons":                        {"", true, 1},
	"roper#tendril":                     {"", true, 6},
	"rug-of-smothering#smother":         {"Medium", true, 1},
	"salamander#tail":                   {"", true, 1},
	"tarrasque#bite":                    {"", true, 1},
	"tyrannosaurus-rex#bite":            {"Medium", true, 1},
}

func TestIssue1476_TheGripOfEverySRDAttack(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	got := map[string]gripOf{}
	for _, key := range sortedKeys(c.c.monsterPlans) {
		for _, a := range c.c.monsterPlans[key].Actions {
			if h := a.HitCondition; h != nil {
				got[strings.TrimPrefix(a.Key, "monster:")] = gripOf{h.MaxSize, h.Restrained, h.MaxHeld}
			}
		}
	}
	for name, want := range srdGrips {
		if g, ok := got[name]; !ok || g != want {
			t.Errorf("%s: %+v (read %v), want %+v", name, g, ok, want)
		}
	}
	for name := range got {
		if _, ok := srdGrips[name]; !ok {
			t.Errorf("%s grapples and is not listed: %+v", name, got[name])
		}
	}
}
