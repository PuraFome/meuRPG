package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A summoned creature that is dismissed (its caster's concentration ends) takes with it its own question and the questions of the
// attacks on the offers made on it (RN-31).

// wolfFight is the summoners' fight on the first wolf's turn, with the wolf next to the Goblin and to Toren.
func wolfFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET grid_col = 3, grid_row = 4 WHERE id = $1`, a.id(t, "Lobo atroz 1"))
	e = a.passTo(t, e, "Lobo atroz 1")
	return a, e
}

// dismissWolves ends the druid's concentration, which dismisses the wolves.
func dismissWolves(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.conditions(t, a.master, e, "Sálvia", nil, false, true); err != nil {
		t.Fatalf("SetCombatantConditions(end the concentration) error = %v", err)
	}
}

// wantTorenAttacks passes the turns to Toren and has him attack the Goblin: the next roll is accepted.
func wantTorenAttacks(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	e = a.passTo(t, e, "Toren")
	a.h.roller.queue(2)
	res, err := a.attack(t, a.caio, e, "Toren", battleaxe, "Goblin", inAppRoll)
	if err != nil || res.GetHeldRollOffer() != nil {
		t.Errorf("Toren's next attack = %v, %v; want it accepted with no question", res, err)
	}
}

func TestADismissedCreatureTakesItsOwnQuestion(t *testing.T) {
	t.Parallel()
	a, e := wolfFight(t)
	a.giveCombatantDie(t, "Lobo atroz 1", e)
	a.h.roller.queue(2)
	res, err := a.attack(t, a.bia, e, "Lobo atroz 1", direWolfBite, "Goblin", inAppRoll)
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" {
		t.Fatalf("the wolf's attack = %v, %v; want the die's question", res, err)
	}
	party := favorPartyOf(t, a)
	dismissWolves(t, a, e)
	wantQuestionOver(t, party, id, false)
	nobodyHasQuestions(t, a)
	wantTorenAttacks(t, a, e)
}

// The reactor is the Goblin, hostile to the wolf, with a Bardic die: the question of its attack is the master's. A creature holds no
// Inspiration, so none is spent.
func TestADismissedMoverTakesTheQuestionOfTheAttackOnItsOffer(t *testing.T) {
	t.Parallel()
	a, e := wolfFight(t)
	party := favorPartyOf(t, a)
	a.giveCombatantDie(t, "Goblin", e)
	offer := a.mustOffer(t, e, "Lobo atroz 1", "Goblin").GetOpportunityOfferId()
	a.h.roller.queue(2)
	res, err := a.strikeOffer(t, a.master, e, "Goblin", sword, "Lobo atroz 1", offer, inAppRoll)
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" {
		t.Fatalf("the offer's attack = %v, %v; want the die's question", res, err)
	}
	dismissWolves(t, a, e)
	wantQuestionOver(t, party, id, false)
	nobodyHasQuestions(t, a)
	wantGoblinAttacks(t, a, e, id)
}

// wantGoblinAttacks passes the turns to the Goblin and has it attack Toren: the roll is accepted, and since the Goblin still holds its
// die, it keeps a question of its own.
func wantGoblinAttacks(t *testing.T, a *armed, e *playv1.Encounter, dropped string) {
	t.Helper()
	e = a.passTo(t, e, "Goblin")
	a.h.roller.queue(2)
	res, err := a.attack(t, a.master, e, "Goblin", sword, "Toren", inAppRoll)
	if id := res.GetHeldRollOffer().GetHoldId(); err != nil || id == "" || id == dropped {
		t.Errorf("the Goblin's next attack = %v, %v; want it accepted with a new question for the die", res, err)
	}
}
