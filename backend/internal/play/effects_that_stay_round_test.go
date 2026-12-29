package play

import (
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The time of the condition a creature's action gives (RN-39), and the immunity an effect gives against a creature's
// action and a trap. These tests need the database.

const (
	restrainedKey = "condition:restrained"
	charmedKey    = "condition:charmed"
)

func TestAGorgonsRestraintGoesWithTheFight(t *testing.T) {
	t.Parallel()
	a, e, gorgon := creatureFight(t, true, "monster:gorgon", false)
	speed := a.speedOf(t, "Toren")
	a.h.roller.queue(1)
	res := a.mustUseAction(t, a.master, e, gorgon, "monster:gorgon#petrifying-breath", []string{"Toren"})
	if !hasCondition(res.GetEncounter(), t, "Toren", restrainedKey) {
		t.Fatalf("Toren's conditions = %v, want restrained", byLabel(t, res.GetEncounter(), "Toren").GetConditions())
	}
	a.endCombat(t, e)
	a.wantRowsHeld(t, "after the fight", a.toren.GetId(), restrainedKey, 0)
	next := a.begin(t, a.monsterSetup(t, true))
	if hasCondition(next, t, "Toren", restrainedKey) || a.speedOf(t, "Toren") != speed {
		t.Errorf("in the next fight Toren has %v and speed %d, want no restraint and speed %d", byLabel(t, next, "Toren").GetConditions(), a.speedOf(t, "Toren"), speed)
	}
}

func TestACharmOfADayStaysAfterTheFight(t *testing.T) {
	t.Parallel()
	a, e, fiend := creatureFight(t, true, "monster:succubus-incubus", false)
	a.h.roller.queue(1)
	a.mustUseAction(t, a.master, e, fiend, "monster:succubus-incubus#charm", []string{"Toren"})
	a.endCombat(t, e)
	a.wantRowsHeld(t, "after the fight", a.toren.GetId(), charmedKey, 1)
}

func TestHeroismKeepsAMummysGlareFromFrightening(t *testing.T) {
	t.Parallel()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	a.catalogEffect(t, e, heroismKey, "Toren", "")
	a.h.roller.queue(1)
	res := a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
	if hasCondition(res.GetEncounter(), t, "Toren", frightenedC) || hitOn(res, a.id(t, "Toren")).GetConditionApplied() {
		t.Errorf("Toren's conditions = %v under Heroism, want not frightened", byLabel(t, res.GetEncounter(), "Toren").GetConditions())
	}
}

func TestHeroismKeepsATrapFromFrightening(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	p := r.trap(t, "Vulto", 8, 7, func(s *mapsv1.TrapSpec) {
		s.Trigger = rulesv1.TrapTrigger_TRAP_TRIGGER_MANUAL
		s.Effect = &rulesv1.TrapEffect{
			Targets:    rulesv1.TrapTargets_TRAP_TARGETS_MANUAL,
			Conditions: []*rulesv1.TrapCondition{{ConditionKey: frightenedC, DurationPt: "1 minuto"}},
		}
	})
	e := r.fight(t)
	r.catalogEffect(t, e, heroismKey, "Toren", "")
	r.prick(t, p)
	if after := r.get(t, r.master); hasCondition(after, t, "Toren", frightenedC) {
		t.Errorf("Toren's conditions = %v under Heroism, want not frightened", byLabel(t, after, "Toren").GetConditions())
	}
}
