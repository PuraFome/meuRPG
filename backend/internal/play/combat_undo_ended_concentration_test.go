package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A concentration that a damage or a cast ended comes back with the undo of that action.

// fireballOnGoblins casts a Fireball that every creature fails to save against and returns the
// cast's damage on Goblin 1, still to roll: rolling it fells the three Goblins.
func fireballOnGoblins(t *testing.T, c *cave) string {
	t.Helper()
	c.h.roller.queue(1, 1, 1, 1)
	cast := c.mustCastArea(t, c.ana, "Pensantus", fireball, slotOfLevel(3), at(20, 7), nil)
	pendings := cast.GetCast().GetPendingDamages()
	i := slices.IndexFunc(pendings, func(p *playv1.PendingDamage) bool { return p.GetTargetId() == c.id(t, "Goblin 1") })
	if i < 0 {
		t.Fatalf("no pending damage for Goblin 1 in %v", pendings)
	}
	return pendings[i].GetId()
}

// fellGoblins rolls the Fireball's damage and requires the Goblins named to concentrate on nothing.
func fellGoblins(t *testing.T, c *cave, e *playv1.Encounter, pending string, concentrating ...string) {
	t.Helper()
	c.h.roller.queue(2, 2, 2, 2, 2, 2, 2, 2)
	c.mustDamage(t, c.ana, e, pending, inAppDamage)
	for _, label := range concentrating {
		if got := c.concentrationAs(t, c.master, label); got != "" {
			t.Fatalf("%s concentrates on %q after the damage, want none", label, got)
		}
	}
}

func TestUndoOfAreaDamageGivesEveryConcentrationBack(t *testing.T) {
	t.Parallel()
	c := newAreaCave(t)
	e := c.areaFight(t)
	c.mustAddEffect(t, e, holdPerson, []string{"Brisa"}, withCaster(t, c.armed, "Goblin 2"))
	c.concentrate(t, "Goblin 1", huntersMark)
	pending := fireballOnGoblins(t, c)

	newUndoWatch(t, c.armed).run(t, "a Fireball that fells two concentrating Goblins", nil, func() {
		fellGoblins(t, c, e, pending, "Goblin 1", "Goblin 2")
	})
}

func TestUndoOfAreaDamageGivesAnotherTargetsHuntersMarkBack(t *testing.T) {
	t.Parallel()
	c := newAreaCave(t)
	e := c.areaFight(t)
	markWithHuntersMark(t, c.armed, e, "Goblin 2", "Brisa")
	pending := fireballOnGoblins(t, c)

	newUndoWatch(t, c.armed).run(t, "a Fireball that fells a Goblin holding Hunter's Mark", nil, func() {
		fellGoblins(t, c, e, pending, "Goblin 2")
		if huntersMarkOn(t, c.get(t, c.master), "Brisa") != nil {
			t.Fatal("Brisa is still marked after the Goblin's concentration ended")
		}
	})
}

// The d4 of Resistance that a trap's save spends ends the spell and the caster's concentration.
func TestUndoOfATrapWhoseSaveSpendsResistance(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	statue := r.trap(t, "Estátua de Fogo", 15, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{
			Save: &rulesv1.TrapSaveEffect{
				Ability: rulesv1.Ability_ABILITY_DEXTERITY, Dc: 12, AppliesTo: rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT,
				OnFail: &rulesv1.TrapOnFail{Damage: []*rulesv1.TrapDamage{{Dice: "1d6", DamageTypeKey: "damage-type:fire"}}},
				OnPass: rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE,
			},
			Targets: rulesv1.TrapTargets_TRAP_TARGETS_MANUAL,
		}
	})
	e := r.fight(t)
	r.mustAddEffect(t, e, resistanceKey, []string{"Toren"}, withCaster(t, r.armed, "Brisa"))
	toren := r.id(t, "Toren")

	newUndoWatch(t, r.armed).run(t, "a trap's save that spends Resistance", nil, func() {
		r.h.roller.queue(10, 4, 3)
		if _, err := r.fireByHand(t, statue, toren); err != nil {
			t.Fatalf("FireTrap() error = %v", err)
		}
		if cardOf(t, byLabel(t, r.get(t, r.master), "Toren"), resistanceKey) != nil {
			t.Fatal("Toren still has Resistance after the save")
		}
		if got := r.concentrationAs(t, r.master, "Brisa"); got != "" {
			t.Fatalf("Brisa concentrates on %q after the die was spent, want none", got)
		}
	})
}

// Pensantus is held by his own Hold Person: one undo takes the whole cast back, and the action
// before it can be undone next.
func TestUndoOfACasterHeldByItsOwnHoldPerson(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	w := newUndoWatch(t, a) // before the damage: the vitals it corrects would close the undo chain
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	damage := lastUndoable(t, a)

	w.run(t, "a Hold Person on its own caster", nil, func() {
		a.h.roller.queue(1)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Pensantus"), noCastRoll)
		if got := a.concentrationAs(t, a.master, "Pensantus"); got != "" {
			t.Fatalf("held, Pensantus concentrates on %q, want none", got)
		}
	})
	if got := lastUndoable(t, a); got != damage {
		t.Errorf("the log offers the undo of %q, want the damage, %q", got, damage)
	}
}

// A damage event stored without the list of the concentration end lines is undone by the group of
// its pending damage, as before.
func TestUndoOfADamageEventWithoutConcentrationEnds(t *testing.T) {
	t.Parallel()
	c := newAreaCave(t)
	e := c.areaFight(t)
	c.concentrate(t, "Goblin 1", huntersMark)
	fellGoblins(t, c, e, fireballOnGoblins(t, c), "Goblin 1")
	tag, err := c.h.pool.Exec(t.Context(), `UPDATE session_events SET payload = payload - 'concentration_ends' WHERE payload ? 'concentration_ends'`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("strip the field: %v rows, error = %v", tag.RowsAffected(), err)
	}
	if err := c.undo(t, c.master, e, lastUndoable(t, c.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	if got := c.concentrationAs(t, c.master, "Goblin 1"); got != huntersMark {
		t.Errorf("after the undo Goblin 1 concentrates on %q, want %q", got, huntersMark)
	}
}
