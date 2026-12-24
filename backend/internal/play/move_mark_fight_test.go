package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The parties and fights of the tests of the mark of a weapon cantrip (move_mark_*_test.go). The names are invented.

const markRow = emberKey + "@equipment:dagger"

// markHeroes makes the cantrip that marks and the party: Toren, a fighter of the level and wizard 1 with the
// cantrip, Pensantus, a gnome wizard, and Brisa, who has the cantrip too.
func markHeroes(t *testing.T, a *armed, fighter int32) {
	t.Helper()
	a.createEmber(t, &rulesv1.TableSpellWeaponAttack{
		OnMove: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"},
	})
	a.toren = a.emberHero(t, a.caio, "Toren", fighter)
	a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
		&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
	a.bri = a.emberHero(t, a.bia, "Brisa", 5)
}

// markParty is an armed table with markHeroes and a goblin that does not die of one hit.
func markParty(t *testing.T, fighter int32) *armed {
	t.Helper()
	a := newArmedWith(t, func(a *armed) { markHeroes(t, a, fighter) })
	a.goblin = a.master.npc(t, a.campaignID, "Goblin", 100, 12)
	return a
}

// markPlan has Toren and Brisa beside the goblin; the players' d20 say who goes first.
func (a *armed) markPlan(players map[string]int32) plan {
	return plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{6}, // above Brisa's 3, so no tie
		players:  players,
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Brisa": {4, 4}},
	}
}

// goblinThenBrisa is the order Toren (20), Pensantus (12), Goblin (6), Brisa (3).
var goblinThenBrisa = map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}

// startInOrder starts the plan and checks the order of Toren, Pensantus, the goblin and Brisa, which the tests of
// the mark count on.
func (a *armed) startInOrder(t *testing.T, p plan) *playv1.Encounter {
	t.Helper()
	e := a.start(t, p)
	wantMarkOrder(t, e)
	return e
}

// wantMarkOrder checks that the goblin's turn comes after Pensantus's and before Brisa's, both after Toren's.
func wantMarkOrder(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	four := []string{"Toren", "Pensantus", "Goblin", "Brisa"}
	got := slices.DeleteFunc(labels(e), func(l string) bool { return !slices.Contains(four, l) })
	if !slices.Equal(got, four) {
		t.Fatalf("the order = %v, want %v", got, four)
	}
}

// markHit has the attacker hit the target with the cantrip's dagger and roll the hit's damage.
func (a *armed) markHit(t *testing.T, u *user, e *playv1.Encounter, attacker, target string) {
	t.Helper()
	hit := a.mustAttack(t, u, e, attacker, markRow, target, d20(15))
	a.mustDamage(t, u, e, hit.GetPendingDamage().GetId(), inAppDamage)
}

// wantWaiting checks how many damages still to roll u reads for the combatant of the label.
func (a *armed) wantWaiting(t *testing.T, u *user, e *playv1.Encounter, label, when string, want int) []*playv1.PendingDamage {
	t.Helper()
	got := a.waitingOf(t, u, e, label)
	if len(got) != want {
		t.Fatalf("%s: the waiting damages of %s = %v, want %d", when, label, got, want)
	}
	return got
}
