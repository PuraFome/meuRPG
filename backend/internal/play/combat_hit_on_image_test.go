package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// An attack that strikes an image of Mirror Image hits no creature (SRD 5.1): the bearer takes no rider, no
// lasting effect, no mark, no second creature and no damage, and no use of a rider is spent. These tests need the
// database.

// mirrorWizard is Pensantus with Mirror Image.
func (a *armed) mirrorWizard(t *testing.T) *charactersv1.Character {
	t.Helper()
	spells := []string{mirrorKey}
	return a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5, weaponScores(), nil, []string{fireBolt}, spells, spells)
}

// mirrorTargetFight is the fight with the attacker at (3, 3), Pensantus with the images beside it and the goblin
// beside Pensantus, at the attacker's turn.
func (a *armed) mirrorTargetFight(t *testing.T, attacker string) *playv1.Encounter {
	t.Helper()
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Pensantus": 18, attacker: 10, "Brisa": 1},
		reveal:   []string{"Goblin"},
		at:       map[string][2]int32{attacker: {3, 3}, "Pensantus": {4, 3}, "Goblin": {5, 3}, "Brisa": {10, 8}},
	})
	a.mirror(t, e)
	a.mustMirror(t)
	return a.passTo(t, e, attacker)
}

func TestAWeaponCantripOnAnImageMarksNobodyAndAsksNoSecondCreature(t *testing.T) {
	t.Parallel()
	h := swordMage("equipment:dagger")
	h.mirrorer, h.onMove, h.second = true, true, true
	a := weaponCantripParty(t, h)
	e := a.mirrorTargetFight(t, "Toren")
	res := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Pensantus", typedBoth(14, 15))
	wantStruck(t, "the cantrip", res.GetRoll().GetDuplicateRoll(), true, true, 2)
	if res.GetPendingDamage() != nil || len(a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()) != 0 {
		t.Errorf("pending damages = %v, want none", res.GetPendingDamage())
	}
	if card := cardOf(t, byLabel(t, a.get(t, a.master), "Pensantus"), emberKey); card != nil {
		t.Errorf("Pensantus carries %v, want no mark", card)
	}
}

// Orla, an enemy, strikes an image of Pensantus: no offer. The same hit past the images opens it.
func TestAFeaturesPushOnAnImageSpendsNothing(t *testing.T) {
	t.Parallel()
	var race string
	a := newArmedWith(t, func(a *armed) {
		race = riderRace(t, a, moveEffect(rules.ForcedMovePush, 10, rules.ExtraDamageOncePerTurn))
		a.toren = a.caio.hero(t, a.campaignID, "Ragna", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 10), []string{greataxe}, nil)
		a.pens = a.mirrorWizard(t)
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	orla := a.featureNPC(t, race)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: orla.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Pensantus": 18, "Ragna": 10, "Brisa": 1},
		reveal:   []string{"Orla"},
		at:       map[string][2]int32{"Pensantus": {3, 3}, "Orla": {4, 3}, "Ragna": {10, 3}, "Brisa": {10, 8}},
	})
	a.mirror(t, e)
	a.mustMirror(t)
	e = a.passTo(t, e, "Orla")
	res := a.mustAttack(t, a.master, e, "Orla", greataxe, "Pensantus", typedBoth(14, 15))
	wantStruck(t, "the axe", res.GetRoll().GetDuplicateRoll(), true, true, 2)
	if res.GetPendingDamage() != nil || len(a.featureOffers(t, a.master)) != 0 {
		t.Errorf("pending damage = %v, offers = %v, want neither", res.GetPendingDamage(), a.featureOffers(t, a.master))
	}
	// The second attack misses the images and hits Pensantus: the push of once a turn is still there.
	pd := a.mustAttack(t, a.master, e, "Orla", greataxe, "Pensantus", typedBoth(2, 18)).GetPendingDamage()
	a.mustDamage(t, a.master, e, pd.GetId(), typedDamage(2))
	if _, err := a.settle(t, a.master, e, pd.GetId(), true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	a.oneFeatureOffer(t, a.master)
}
