package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A concentration on a spell that holds nobody ends (SRD 5.1: Hold Person and Ray of Enfeeblement end for a target that
// saves). These tests need the database.

const suggestionSpell = "spell:suggestion"

func (a *armed) wantOn(t *testing.T, when, label, spell string) {
	t.Helper()
	if got := a.concentratingOn(t, label); got != spell {
		t.Errorf("%s: %s concentrates on %q, want %q", when, label, got, spell)
	}
}

func TestConcentrationOnACastThatHoldsNobodyEnds(t *testing.T) {
	t.Parallel()
	t.Run("every target saves", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "after the save", "Pensantus", "")
		if got := usedSlots(a.vitals(t, a.pens), 2); got != 1 {
			t.Errorf("slots spent = %d, want 1", got)
		}
		a.correct(t, a.pens, hpIs(a.vitals(t, a.pens).GetHitPointsCurrent()-3))
		if w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE); w != nil {
			t.Errorf("damage asks %v, want no concentration save", w)
		}
	})
	t.Run("the undo of that cast", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.undoLast(t, e)
		a.wantOn(t, "after the undo", "Pensantus", "")
		if got := usedSlots(a.vitals(t, a.pens), 2); got != 0 {
			t.Errorf("slots spent after the undo = %d, want 0", got)
		}
	})
	t.Run("an attack that misses", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1)
		a.mustCast(t, a.ana, e, "Pensantus", enfeebleSpell, slotOfLevel(2), a.at(t, "Goblin"), poolInApp)
		a.wantOn(t, "after the miss", "Pensantus", "")
	})
	t.Run("a spell the app narrates keeps it", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(20)
		a.mustCast(t, a.ana, e, "Pensantus", suggestionSpell, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "after the cast", "Pensantus", suggestionSpell)
	})
}

func TestConcentrationEndsWithTheLastSave(t *testing.T) {
	t.Parallel()
	t.Run("the only target saves at the end of its turn", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		a.wantOn(t, "held", "Pensantus", holdPerson)
		a.endOfTurnSave(t, e, "Goblin", 20)
		a.wantOn(t, "after the save", "Pensantus", "")
		if got := a.concentrationLines(t, a.master, e); got != 1 {
			t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
		}
	})
	t.Run("one of two targets is still held", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		a.h.roller.queue(1, 1)
		a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(3), a.at(t, "Goblin", "Capitão Goblin"), noCastRoll)
		a.endOfTurnSave(t, e, "Goblin", 20)
		a.wantOn(t, "after one save", "Pensantus", holdPerson)
	})
	t.Run("an effect of its own for each target", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t, banditA, banditB)
		a.h.roller.queue(1, 1)
		a.mustCast(t, a.ana, e, "Pensantus", slowSpell, slotOfLevel(3), a.at(t, "Bandido", "Bandida"), noCastRoll)
		a.endOfTurnSave(t, e, "Bandido", 20)
		a.wantOn(t, "after one save", "Pensantus", slowSpell)
	})
}

// The quiet save of a hidden creature holds the concentration until the master answers it, and the line that says it ended
// is the master's (RN-10).
func TestConcentrationWaitsForTheQuietSaveOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	w := cloudAt(t, a, 10, 5, 1)
	a.wantOn(t, "with the save waiting", "Pensantus", charmCloud)
	a.mustResist(t, w, "Draco")
	a.wantOn(t, "after the creature resisted", "Pensantus", "")
	if got := a.concentrationLines(t, a.ana, e); got != 0 {
		t.Errorf("the player reads %d lines of a concentration that ended, want none", got)
	}
	a.undoLast(t, e)
	a.wantOn(t, "after the undo", "Pensantus", charmCloud)
}

// A creature that falls while its kept save waits takes nothing from the cast, and nobody is left to hold.
func TestConcentrationEndsWhenTheOnlyQuietTargetFallsBeforeTheAnswer(t *testing.T) {
	t.Parallel()
	a, e := quietFight(t, []string{"Draco"}, "Draco")
	w := cloudAt(t, a, 10, 5, 1)
	if _, err := a.adjustHP(t, e, "Draco", damageHP(1000)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.mustResist(t, w) // the master passes
	a.wantOn(t, "after the answer", "Pensantus", "")
	if got := a.concentrationLines(t, a.ana, e); got != 0 {
		t.Errorf("the player reads %d lines of a concentration that ended, want none", got)
	}
}

// The line of a hidden caster's concentration ending is the master's.
func TestTheEndOfAHiddenCastersConcentrationIsTheMasters(t *testing.T) {
	t.Parallel()
	a, e := holdTable(t)
	a.setHidden(t, e, "Goblin")
	a.catalogEffect(t, e, holdPerson, "Toren", "Goblin")
	a.endOfTurnSave(t, e, "Toren", 20)
	a.wantOn(t, "after the save", "Goblin", "")
	a.wantEndedForTheMasterAlone(t, e)
}

// A visible caster's line is the master's too when every target was hidden: the player reads the mark go and no more.
func TestTheEndOfAConcentrationOnAHiddenTargetIsTheMasters(t *testing.T) {
	t.Parallel()
	a, e := holdTable(t)
	a.setHidden(t, e, "Goblin")
	a.catalogEffect(t, e, holdPerson, "Goblin", "Pensantus")
	a.endOfTurnSave(t, e, "Goblin", 20)
	if got := byLabel(t, a.get(t, a.ana), "Pensantus").GetConcentrationSpell(); got != "" {
		t.Errorf("Pensantus's player reads the concentration %q, want none", got)
	}
	a.wantEndedForTheMasterAlone(t, e)
}

func (a *armed) concentrationLines(t *testing.T, u *user, e *playv1.Encounter) (n int) {
	t.Helper()
	for _, en := range a.logEntries(t, u, e) {
		if en.GetConcentrationEnded() {
			n++
		}
	}
	return n
}

func (a *armed) wantEndedForTheMasterAlone(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	if got := a.concentrationLines(t, a.master, e); got != 1 {
		t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
	}
	if got := a.concentrationLines(t, a.ana, e); got != 0 {
		t.Errorf("a player reads %d lines of the concentration that ended, want none", got)
	}
}

// A spell attack whose hit is stopped by Shield holds nobody: the concentration ends once, and its undo gives it back.
func TestAHitThatShieldStopsEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a := newDuel(t, tempMod())
	e := a.hitFight(t)
	a.mustCast(t, a.ana, e, "Pensantus", tableMark, slotOfLevel(1), a.at(t, "Brisa"), d20Face(7))
	a.wantOn(t, "with the hit waiting", "Pensantus", tableMark)
	w := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_SHIELD)
	if w == nil {
		t.Fatal("Brisa has no Shield window")
	}
	a.mustAnswer(t, a.bia, e, w.GetId(), useAnswer(1))
	a.wantOn(t, "after Shield", "Pensantus", "")
	if got := a.concentrationLines(t, a.master, e); got != 1 {
		t.Errorf("the master reads %d lines of the concentration that ended, want 1", got)
	}
	a.undoLast(t, e)
	a.wantOn(t, "after the undo", "Pensantus", tableMark)
}

// Web holds its area with nobody caught: a save against it ends nothing.
func TestAWebKeepsItsConcentrationAfterTheSave(t *testing.T) {
	t.Parallel()
	c := goblinStart(t)
	c.h.roller.queue(20)
	c.answerStart(t, c.master, effectSaveInApp)
	c.wantOn(t, "after the save", "Pensantus", webKey)
	if got := len(zonesOf(c.get(t, c.master), webKey)); got != 1 {
		t.Errorf("webs on the map = %d, want 1", got)
	}
}

// Hunter's Mark may move to another creature when its target drops, so the concentration stays.
func TestHuntersMarkKeepsItsConcentrationWhenTheTargetDrops(t *testing.T) {
	t.Parallel()
	a := newRangers(t)
	e := a.castersFight(t, 1)
	a.passTo(t, e, "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", huntersMark, slotOfLevel(1), a.at(t, "Goblin"), noCastRoll)
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(500)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.wantOn(t, "after the target drops", "Brisa", huntersMark)
}

// Who falls in one change stops concentrating, and what the concentration held leaves a target that comes later in the
// same change.
func TestAConcentrationLostInAChangeLeavesTheLaterTargets(t *testing.T) {
	t.Parallel()
	incapacitate := func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.Encounter {
		t.Helper()
		return a.mustAddEffect(t, e, hypnoticSpell, []string{"Brisa", "Toren"}, nil).GetEncounter()
	}
	t.Run("Shield of Faith", func(t *testing.T) {
		t.Parallel()
		a := newCastersWithShieldOfFaith(t)
		a.castersFight(t, 1)
		e := a.turnOf(t, "Brisa")
		before := byLabel(t, e, "Toren").GetArmorClassBonus()
		a.mustCast(t, a.bia, e, "Brisa", shieldOfFaithKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
		toren := byLabel(t, incapacitate(t, a, e), "Toren")
		if got := toren.GetArmorClassBonus(); got != before {
			t.Errorf("Toren's armor class bonus = %d, want %d", got, before)
		}
		if f := cardOf(t, toren, shieldOfFaithKey); f != nil {
			t.Errorf("the Shield of Faith card is still on Toren: %v", f)
		}
	})
	t.Run("Hold Person", func(t *testing.T) {
		t.Parallel()
		a := newCastersWithShieldOfFaith(t)
		a.castersFight(t, 1)
		e := a.turnOf(t, "Brisa")
		a.catalogEffect(t, e, holdPerson, "Toren", "Brisa")
		if !hasCondition(a.get(t, a.master), t, "Toren", paralyzedC) {
			t.Fatal("Toren is not paralyzed: the test proves nothing")
		}
		if got := byLabel(t, incapacitate(t, a, e), "Toren"); cardOf(t, got, holdPerson) != nil || hasCondition(a.get(t, a.master), t, "Toren", paralyzedC) {
			t.Errorf("Toren is still held: conditions %v", got.GetConditions())
		}
	})
}
