package play

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// What goes and comes back with a concentration that being incapacitated ends. These tests need the database.

// concentrationLines counts the lines of the combat's log that say a concentration ended.
func concentrationLines(t *testing.T, a *armed, e *playv1.Encounter) int {
	t.Helper()
	n := 0
	for _, round := range a.log(t, a.master, e).GetRounds() {
		for _, entry := range round.GetEntries() {
			if entry.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_CONDITIONS_CHANGED && entry.GetConcentrationEndedKey() != "" {
				n++
			}
		}
	}
	return n
}

// newIncapTrap is incapByTrap in two steps: the trap is made before the combat's picture is taken, and fired after, so
// that the undo comparison sees only what the firing did.
func newIncapTrap(t *testing.T, r *trapRig) (fire func()) {
	t.Helper()
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: "condition:paralyzed"}}}
	})
	brisa := r.id(t, "Brisa")
	return func() {
		t.Helper()
		if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{brisa} }); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
	}
}

// Each road with an undo leaves the combat as it was before.
func TestUndoComparisonOfAnIncapacitatingCondition(t *testing.T) {
	t.Parallel()
	t.Run("the master's condition:stunned", func(t *testing.T) {
		t.Parallel()
		r, e := newIncapRig(t)
		route := incapByHand("condition:stunned")
		newUndoWatch(t, r.armed).run(t, route.name, nil, func() { wantBlessEnded(t, r, e, route) })
	})
	t.Run("a trap", func(t *testing.T) {
		t.Parallel()
		r, e := newIncapRig(t)
		fire := newIncapTrap(t, r)
		route := incapRoute{name: "a trap", condition: "condition:paralyzed", apply: func(*testing.T, *trapRig, *playv1.Encounter) { fire() }}
		newUndoWatch(t, r.armed).run(t, route.name, nil, func() { wantBlessEnded(t, r, e, route) })
	})
	t.Run("Sleep", func(t *testing.T) {
		t.Parallel()
		r, e := newIncapRig(t)
		r.mustMove(t, r.master, "Brisa", 12, 7)
		e = r.passTo(t, e, "Pensantus")
		newUndoWatch(t, r.armed).run(t, "Sleep", nil, func() {
			r.h.roller.queue(8, 8, 8, 8, 8)
			r.mustCast(t, r.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), r.at(t, "Brisa"), poolInApp)
			if got := r.concentrationAs(t, r.master, "Brisa"); got != "" {
				t.Fatalf("asleep, Brisa concentrates on %q, want none", got)
			}
		})
	})
}

// The effect of Hold Person is a lasting one: it ends the concentration with one line, and the undo of the cast gives it
// back.
func TestUndoOfHoldPersonGivesTheConcentrationBack(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.passTo(t, a.closeFight(t), "Pensantus")
	a.concentrate(t, "Goblin", huntersMark)
	newUndoWatch(t, a).run(t, "Hold Person on a caster", nil, func() {
		a.h.roller.queue(1)
		if _, err := a.cast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll); err != nil {
			t.Fatalf("CastSpell(Hold Person) error = %v", err)
		}
		if got := a.concentrationAs(t, a.master, "Goblin"); got != "" || concentrationLines(t, a, e) != 1 {
			t.Fatalf("held, the Goblin concentrates on %q with %d lines, want none and one", got, concentrationLines(t, a, e))
		}
	})
	if got := a.concentrationAs(t, a.master, "Goblin"); got != huntersMark {
		t.Errorf("after the undo the Goblin concentrates on %q, want %q", got, huntersMark)
	}
}

// A creature immune to the condition takes none of it and keeps concentrating.
func TestAnImmuneCreatureKeepsConcentrating(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 2)
	added := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Hidden = "monster:stone-golem", 1, new(false)
	})
	id := added.GetCombatantIds()[0]
	golem := byLabelID(t, a.get(t, a.master), id)
	a.concentrate(t, golem, huntersMark)
	a.coreInTx(t, e.GetId(), func(ctx context.Context, c *combatTx) error {
		cs, err := c.q.ListCombatants(ctx, c.enc.ID)
		if err != nil {
			return err
		}
		who, _ := combatantByID(cs, id)
		return a.h.svc.giveCondition(ctx, c, who, "condition:paralyzed", &castHit{})
	})
	if got := a.concentrationAs(t, a.master, golem); got != huntersMark {
		t.Errorf("the immune golem concentrates on %q, want %q", got, huntersMark)
	}
}

// A condition on somebody already incapacitated ends nothing twice.
func TestASecondIncapacitatingConditionEndsNothingTwice(t *testing.T) {
	t.Parallel()
	r, e := newIncapRig(t)
	r.setConditions(t, e, "Brisa", "condition:stunned")
	r.setConditions(t, e, "Brisa", "condition:stunned", "condition:unconscious")
	incapByTrap(t, r, e)
	if got := concentrationLines(t, r.armed, e); got != 1 {
		t.Errorf("lines that say the concentration ended = %d, want 1", got)
	}
}

// A readied spell's hold is lost with its caster's concentration, and the undo makes it wait again.
func TestAnIncapacitatedReadierLosesTheHeldSpell(t *testing.T) {
	t.Parallel()
	r, e := newIncapRig(t)
	e = r.passTo(t, r.passTo(t, e, "Pensantus"), "Brisa")
	r.mustReady(t, r.bia, r.readySpell(t, e, "Brisa", sacredFlame, 0, "Capitão Goblin"))
	held := r.concentrationAs(t, r.master, "Brisa")
	if held == "" || held == blessKey {
		t.Fatalf("setup: Brisa concentrates on %q, want the readied spell", held)
	}
	fire := newIncapTrap(t, r)
	newUndoWatch(t, r.armed).run(t, "a trap on a readier", nil, func() {
		fire()
		if got := r.concentrationAs(t, r.master, "Brisa"); got != "" {
			t.Fatalf("paralyzed, Brisa holds %q, want none", got)
		}
	})
	if got := r.concentrationAs(t, r.master, "Brisa"); got != held {
		t.Errorf("after the undo Brisa holds %q, want %q", got, held)
	}
}

// newIncapRigWith is newIncapRig with another caster as Brisa.
func newIncapRigWith(t *testing.T, class string, spells []string) (*trapRig, *playv1.Encounter) {
	t.Helper()
	r := newTrapRigOn(t, newCaveFrom(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, abilities(10, 14, 12, 10, 8), nil, []string{fireBolt})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", class, "race:human", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, nil, nil, nil, spells)
	}))
	e := r.passTo(t, r.fight(t), "Brisa")
	return r, e
}

// The creatures of a druid's spell leave with the concentration and come back with the undo.
func TestUndoBringsBackTheDruidsCreatures(t *testing.T) {
	t.Parallel()
	r, e := newIncapRigWith(t, "class:druid", []string{conjureAnimals})
	if _, err := r.cast(t, r.bia, e, "Brisa", conjureAnimals, slotOfLevel(3), nil, func(q *playv1.CastSpellRequest) {
		q.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 11}
		q.Summon = &playv1.SummonChoice{Option: 1, CreatureKeys: []string{direWolf, direWolf}}
	}); err != nil {
		t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
	}
	with := len(r.get(t, r.master).GetCombatants())
	fire := newIncapTrap(t, r)
	newUndoWatch(t, r.armed).run(t, "a trap on a druid with creatures", nil, func() {
		fire()
		if got := len(r.get(t, r.master).GetCombatants()); got != with-2 {
			t.Fatalf("combatants = %d after the druid was paralyzed, want %d without the wolves", got, with-2)
		}
	})
	if got := len(r.get(t, r.master).GetCombatants()); got != with {
		t.Errorf("combatants = %d after the undo, want %d", got, with)
	}
}

// The Hunter's Mark leaves with the concentration and comes back with the undo.
func TestUndoBringsBackTheHuntersMark(t *testing.T) {
	t.Parallel()
	r, e := newIncapRigWith(t, "class:ranger", []string{huntersMark})
	r.put(t, "Capitão Goblin", 3, 7) // next to Brisa, in her sight
	r.mustCast(t, r.bia, e, "Brisa", huntersMark, slotOfLevel(1), r.at(t, "Capitão Goblin"), noCastRoll)
	fire := newIncapTrap(t, r)
	newUndoWatch(t, r.armed).run(t, "a trap on a ranger with a mark", nil, func() {
		fire()
		if huntersMarkOn(t, r.get(t, r.master), "Capitão Goblin") != nil {
			t.Fatal("the mark is still there after the ranger was paralyzed")
		}
	})
	if huntersMarkOn(t, r.get(t, r.master), "Capitão Goblin") == nil {
		t.Error("the undo did not give the mark back")
	}
}

// An event stored without the field of the ended concentrations undoes as it did: the concentration stays ended.
func TestUndoOfAnEventWithoutEndedConcentrations(t *testing.T) {
	t.Parallel()
	r, e := newIncapRig(t)
	incapByTrap(t, r, e)
	tag, err := r.h.pool.Exec(t.Context(), `UPDATE session_events SET payload = payload - 'ended_concentrations' WHERE payload ? 'ended_concentrations'`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("strip the field: %v rows, error = %v", tag.RowsAffected(), err)
	}
	if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := r.concentrationAs(t, r.master, "Brisa"); got != "" || hasCondition(r.get(t, r.master), t, "Brisa", "condition:paralyzed") {
		t.Errorf("after the undo Brisa concentrates on %q, want none and no condition", got)
	}
}

func giveOutside(t *testing.T, a *armed, c *charactersv1.Character, condition string) {
	t.Helper()
	if _, err := a.master.lasting.AddCharacterEffect(t.Context(), connect.NewRequest(&playv1.AddCharacterEffectRequest{
		CampaignId: a.campaignID, CharacterIds: []string{c.GetId()}, CatalogKey: condition, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("AddCharacterEffect(%s) error = %v", condition, err)
	}
}

func TestOutsideACombatAConditionThatDoesNotIncapacitateClosesNothing(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens})
	giveOutside(t, a, a.bri, "condition:prone")
	a.wantBlessRows(t, "after Brisa is knocked prone", 1)
}

func TestOutsideACombatUnconsciousSendsTheCreaturesAway(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	a.mustCastSummon(t, a.bia, a.bri, conjureAnimals, slotOfLevel(3), 1, []string{direWolf, direWolf})
	if got := len(a.mustCreatures(t, a.bia, a.bri)); got != 2 {
		t.Fatalf("setup: creatures = %d, want 2", got)
	}
	giveOutside(t, a, a.bri, "condition:unconscious")
	if got := len(a.mustCreatures(t, a.bia, a.bri)); got != 0 {
		t.Errorf("creatures = %d after the druid fell unconscious, want none", got)
	}
}

func TestOutsideACombatUnconsciousFailsALongCasting(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	start := a.mustCastOut(t, a.bia, a.bri, prayerKey, slotOfLevel(2), false, []*charactersv1.Character{a.toren}).GetCast()
	giveOutside(t, a, a.bri, "condition:unconscious")
	if c := a.castByID(t, a.master, start.GetId()); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_FAILED || c.GetEndReason() != playv1.OutsideCastEnd_OUTSIDE_CAST_END_INTERRUPTED {
		t.Errorf("casting of an unconscious caster = %v, want failed, interrupted", c)
	}
}
