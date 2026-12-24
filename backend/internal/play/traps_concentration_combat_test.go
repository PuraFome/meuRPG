package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A trap's damage that waited from before the fight asks the concentration save of a spell the combat holds (SRD 5.1,
// "Concentration"): the answer says the DC, and the master asks the save with AskConcentrationSave. These need the database.

// wantTrapAsksTheCombat applies the damage twice under one key, checks both answers hold the DC with no cast, and asks the
// save it was for.
func (a *armed) wantTrapAsksTheCombat(t *testing.T, e *playv1.Encounter, who *charactersv1.Character, label, id string, damage, dc int32) {
	t.Helper()
	key := newKey()
	for _, try := range []string{"the first call", "the retry"} {
		if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != dc || res.GetConcentrationCastId() != "" {
			t.Errorf("%s of %s: DC %d on cast %q, want DC %d with no cast", try, who.GetName(), res.GetConcentrationDc(), res.GetConcentrationCastId(), dc)
		}
	}
	if _, err := a.askConcentration(t, a.master, e, label, damage, newKey()); err != nil {
		t.Fatalf("AskConcentrationSave() error = %v", err)
	}
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
		t.Error("no window waits for the save")
	}
}

func TestATrapFromBeforeTheFightAsksTheSaveOfASpellCastInIt(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	id := waitingTrapDamage(t, a, a.pens, 6)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	a.wantTrapAsksTheCombat(t, e, a.pens, "Pensantus", id, 6, 10)
}

func TestATrapFromBeforeTheFightAsksTheSaveOfASpellCarriedIntoIt(t *testing.T) {
	t.Parallel()
	a, _ := barkedDruid(t)
	id := waitingTrapDamage(t, a, a.bri, 24)
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Sálvia": 1},
		at:       map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 5}},
	})
	if a.concentratingOn(t, "Sálvia") == "" {
		t.Fatal("Sálvia does not concentrate in the fight, want the spell carried into it")
	}
	a.wantTrapAsksTheCombat(t, e, a.bri, "Sálvia", id, 24, 12)
}

func TestATrapFromBeforeTheFightAsksNothingOfACombatantThatDoesNotConcentrate(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	id := waitingTrapDamage(t, a, a.pens, 6)
	a.closeFight(t)
	if res := applyTrap(t, a, id, newKey()); res.GetConcentrationDc() != 0 || res.GetConcentrationCastId() != "" {
		t.Errorf("DC %d on cast %q, want none", res.GetConcentrationDc(), res.GetConcentrationCastId())
	}
}

func TestATrapFromBeforeTheFightThatDropsTheCombatantAsksNothing(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	id := waitingTrapDamage(t, a, a.pens, 500)
	a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	key := newKey()
	for _, try := range []string{"the first call", "the retry"} {
		if res := applyTrap(t, a, id, key); res.GetConcentrationDc() != 0 {
			t.Errorf("%s: DC %d at 0 hit points, want 0", try, res.GetConcentrationDc())
		}
	}
}
