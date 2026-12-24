package characters

import (
	"slices"
	"strings"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The attacks of a stat block that never fit on a basic sheet come from the stat block (#1034). These are all of
// the SRD's: the flat ones, those with no damage and those after the third the sheet could write.
var srdNeverFit = []string{
	"monster:badger#bite", "monster:bat#bite", "monster:cat#claws", "monster:crab#claw", "monster:ettercap#web",
	"monster:flying-snake#bite", "monster:giant-spider#web", "monster:guardian-naga#spit-poison", "monster:hawk#talons",
	"monster:homunculus#bite", "monster:lamia#intoxicating-touch", "monster:lizard#bite", "monster:lizardfolk#spiked-shield",
	"monster:octopus#tentacles", "monster:owl#talons", "monster:pit-fiend#tail", "monster:poisonous-snake#bite",
	"monster:quipper#bite", "monster:rat#bite", "monster:raven#beak", "monster:roper#tendril",
	"monster:rug-of-smothering#smother", "monster:scorpion#sting", "monster:spider#bite", "monster:sprite#longsword",
	"monster:sprite#shortbow", "monster:tarrasque#tail", "monster:weasel#bite", "monster:weretiger-hybrid#longbow",
}

func TestNeverFitOfEverySRDCreature(t *testing.T) {
	t.Parallel()
	content := loadRules(t)
	entries, err := content.ListCreatures(rules.CreatureFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		d, _ := content.MonsterDerived(e.Key)
		for _, a := range neverFit(content, d) {
			got = append(got, a.Key)
		}
		// What the rule leaves to the sheet is what a new NPC's sheet holds.
		sheet, err := npcSheetFromCreature(content, e.Key)
		if err != nil {
			t.Fatalf("%s: %v", e.Key, err)
		}
		if added := len(basicDerived(content, sheet).Attacks) - len(sheet.GetAttacks()); added != len(neverFit(content, d)) {
			t.Errorf("%s: %d attacks added to a new NPC's, want the %d that never fit (a name on the sheet hides one)", e.Key, added, len(neverFit(content, d)))
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, srdNeverFit) {
		t.Errorf("never fit = %v, want %v", got, srdNeverFit)
	}
}

// keysOfBasic are the keys of the attacks the combat reads of the sheet.
func keysOfBasic(content *rules.Content, b *charactersv1.BasicSheet) string {
	var keys []string
	for _, a := range basicDerived(content, b).Attacks {
		keys = append(keys, a.Key)
	}
	return strings.Join(keys, " ")
}

func TestBasicDerivedAddsTheAttacksThatNeverFit(t *testing.T) {
	t.Parallel()
	content := loadRules(t)
	sheetOf := func(key string) *charactersv1.BasicSheet {
		b, err := npcSheetFromCreature(content, key)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	const shield = "monster:lizardfolk#spiked-shield"
	want := func(what string, b *charactersv1.BasicSheet, keys string) {
		t.Helper()
		if got := keysOfBasic(content, b); got != keys {
			t.Errorf("%s: attacks = %q, want %q", what, got, keys)
		}
	}
	// An NPC saved with main's three attacks gets the fourth one, and the flat one.
	want("lizardfolk", sheetOf("monster:lizardfolk"), "basic:0 basic:1 basic:2 "+shield)
	want("flying snake", sheetOf("monster:flying-snake"), "monster:flying-snake#bite")
	// The Ink Cloud makes no attack roll.
	want("octopus", sheetOf("monster:octopus"), "monster:octopus#tentacles")

	// One of the three the master took off stays off.
	less := sheetOf("monster:lizardfolk")
	less.Attacks = less.Attacks[:2]
	want("one taken off", less, "basic:0 basic:1 "+shield)

	// One the master typed under the same name wins.
	typed := sheetOf("monster:lizardfolk")
	name := neverFitName(t, content, shield)
	typed.Attacks[2] = &charactersv1.BasicAttack{Name: name, AttackBonus: 9, DamageDiceCount: 1, DamageDiceSides: 4, DamageType: charactersv1.DamageType_DAMAGE_TYPE_PIERCING}
	want("typed by the master", typed, "basic:0 basic:1 basic:2")

	// A sheet with no creature has its own attacks alone.
	want("no creature", &charactersv1.BasicSheet{HitPointsMax: 5, ArmorClass: 10}, "")
}

func neverFitName(t *testing.T, content *rules.Content, key string) string {
	t.Helper()
	plan, ok := content.MonsterActionPlan(key)
	if !ok {
		t.Fatalf("no action %s", key)
	}
	return plan.NamePT
}
