package rules

import (
	"slices"
	"strings"
	"testing"
)

// remindedAttacks are the attacks of the SRD's creatures whose text has something after the hit that the app does
// not resolve (#1637). A change here changes what the master is reminded of.
var remindedAttacks = []string{
	"aboleth#tentacle",
	"ankheg#bite",
	"balor#whip",
	"bearded-devil#beard",
	"bearded-devil#glaive",
	"black-pudding#pseudopod",
	"chain-devil#chain",
	"clay-golem#slam",
	"cloaker#bite",
	"cockatrice#bite",
	"couatl#bite",
	"darkmantle#crush",
	"death-dog#bite",
	"dragon-turtle#tail",
	"drow#hand-crossbow",
	"erinyes#longbow",
	"ettercap#web",
	"fire-elemental#touch",
	"giant-centipede#bite",
	"giant-rat-diseased#bite",
	"giant-spider#bite",
	"giant-spider#web",
	"giant-wasp#sting",
	"giant-wolf-spider#bite",
	"gibbering-mouther#bites",
	"gray-ooze#pseudopod",
	"homunculus#bite",
	"horned-devil#tail",
	"kraken#bite",
	"lamia#intoxicating-touch",
	"magmin#touch",
	"marilith#tail",
	"merrow#harpoon",
	"mimic#pseudopod",
	"mummy#rotting-fist",
	"mummy-lord#rotting-fist",
	"otyugh#bite",
	"phase-spider#bite",
	"pit-fiend#bite",
	"pseudodragon#sting",
	"purple-worm#bite",
	"rakshasa#claw",
	"roper#tendril",
	"rug-of-smothering#smother",
	"salamander#tail",
	"shadow#strength-drain",
	"solar#slaying-longbow",
	"specter#life-drain",
	"sprite#shortbow",
	"stirge#blood-drain",
	"swarm-of-centipedes#bites",
	"vampire-bat#bite",
	"vampire-spawn#bite",
	"vampire-vampire#bite",
	"werebear-bear#bite",
	"werebear-hybrid#bite",
	"wereboar-boar#tusks",
	"wereboar-hybrid#tusks",
	"wererat-hybrid#bite",
	"wererat-rat#bite",
	"weretiger-hybrid#bite",
	"weretiger-tiger#bite",
	"werewolf-hybrid#bite",
	"werewolf-wolf#bite",
	"wight#life-drain",
	"wraith#life-drain",
}

// cardTextOnlyAttacks say more than their plan too, with nothing to remind: another figure of the damage, a note on
// the damage, a choice in place of it, an effect on objects alone, or whom the save is for.
var cardTextOnlyAttacks = []string{
	"barbed-devil#hurl-flame",
	"horned-devil#hurl-flame",
	"ghast#claws",
	"ghoul#claws",
	"gladiator#shield-bash",
	"balor#longsword",
	"djinni#scimitar",
	"druid#quarterstaff",
	"dryad#club",
	"vampire-spawn#claws",
	"vampire-vampire#unarmed-strike",
}

func TestHitTextOfEverySRDAttack(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	more, after := hitTextNames(t, c)
	wantMore := append(slices.Clone(remindedAttacks), cardTextOnlyAttacks...)
	for _, list := range [][]string{more, after, wantMore} {
		slices.Sort(list)
	}
	wantAfter := slices.Sorted(slices.Values(remindedAttacks))
	if !slices.Equal(after, wantAfter) {
		t.Errorf("reminded attacks:\n got %q\nwant %q", after, wantAfter)
	}
	if !slices.Equal(more, wantMore) {
		t.Errorf("attacks whose text says more:\n got %q\nwant %q", more, wantMore)
	}
}

func TestHitTextOfAnAttackThatSaysNothingMore(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"Melee Weapon Attack: +3 to hit. Hit: 5 (1d8 + 1) slashing damage.",
		"A text with no hit.",
	} {
		if got := ReadHitText(ActionPlan{Text: text}); got != (HitText{}) {
			t.Errorf("%q: %+v, want nothing", text, got)
		}
	}
}

// hitTextNames lists the attacks whose text says more and those with something after the hit, and fails an attack
// that says more and counts as read in full.
func hitTextNames(t *testing.T, c *Content) (more, after []string) {
	t.Helper()
	for _, key := range sortedKeys(c.c.monsterPlans) {
		for _, a := range c.c.monsterPlans[key].Actions {
			name := strings.TrimPrefix(a.Key, "monster:")
			if a.Hit.More {
				more = append(more, name)
			}
			if a.Hit.After {
				after = append(after, name)
			}
			if a.Hit.More && a.Class == ActionStructured {
				t.Errorf("%s says more than its plan and counts as read in full", name)
			}
		}
	}
	return more, after
}
