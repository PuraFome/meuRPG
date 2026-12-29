package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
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

// A web restrains nobody who is immune to it, by what it asks at the start of the turn and by what it asks who walks in.
func TestAWebDoesNotHoldWhoIsImmuneToRestrained(t *testing.T) {
	t.Parallel()
	for name, inside := range map[string]bool{"at the start of the turn": true, "coming in": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
				return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
			})
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			c.catalogEffect(t, e, heroismKey, "Goblin", "")
			c.execSQL(t, `UPDATE combatant_states SET modifiers = '[{"kind":"condition_immunity","conditions":["condition:restrained"]}]' WHERE source_key = 'spell:heroism'`)
			if !inside {
				c.mustMove(t, c.master, "Goblin", 15, 7)
			}
			c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil)
			c.h.roller.queue(1)
			if inside {
				c.toStartOf(t, "Goblin")
				c.answerStart(t, c.master, effectSaveInApp)
			} else {
				c.mustMove(t, c.master, "Goblin", 20, 7)
			}
			if c.dieLeft(t) {
				t.Fatal("the save was not rolled: the test proves nothing")
			}
			if hasCondition(c.get(t, c.master), t, "Goblin", restrainedKey) {
				t.Error("the web restrains a goblin immune to it")
			}
		})
	}
}

// dieLeft says a queued die was not rolled.
func (c *cave) dieLeft(t *testing.T) bool {
	t.Helper()
	c.h.roller.mu.Lock()
	defer c.h.roller.mu.Unlock()
	return len(c.h.roller.faces) > 0
}
