package play

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The sources of a combatant's conditions, and the note that one lasts (RN-39): an undo leaves them as the action found
// them, and they end when the condition stops standing by itself. These tests need the database.

func TestAnUndoLeavesTheSourcesOfAConditionAsTheyWere(t *testing.T) {
	t.Parallel()
	t.Run("a cast that held nobody", func(t *testing.T) {
		t.Parallel()
		a, e := holdTable(t)
		newUndoWatch(t, a).run(t, "the cast", nil, func() {
			a.h.roller.queue(20)
			a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
		})
	})
	for name, before := range map[string][]string{"a trap's long condition": nil, "a long condition already there": {poisonedKey}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newTrapRig(t)
			p := r.needle(t, "1 hora")
			e := r.fight(t)
			if len(before) > 0 {
				r.setConditions(t, e, "Toren", before...)
			}
			newUndoWatch(t, r.armed).run(t, "the needle", nil, func() { r.prick(t, p) })
		})
	}
	t.Run("a second source of fear", func(t *testing.T) {
		t.Parallel()
		a, e, mummy := creatureFight(t, false, "monster:mummy", false)
		a.frightenedBy(t, e, "Toren", "Goblin")
		newUndoWatch(t, a).run(t, "the glare", nil, func() {
			a.h.roller.queue(1)
			a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
		})
	})
	t.Run("a Shield that ends a concentration", func(t *testing.T) {
		t.Parallel()
		a := newDuel(t, tempMod())
		e := a.hitFight(t)
		a.mustCast(t, a.ana, e, "Pensantus", tableMark, slotOfLevel(1), a.at(t, "Brisa"), d20Face(7))
		w := a.windowOf(t, a.bia, playv1.ReactionKind_REACTION_KIND_SHIELD)
		if w == nil {
			t.Fatal("Brisa has no Shield window")
		}
		newUndoWatch(t, a).run(t, "the Shield", nil, func() { a.mustAnswer(t, a.bia, e, w.GetId(), useAnswer(1)) })
	})
}

// The hour's needle by mistake on a minute's poison, undone, leaves nothing for after the fight.
func TestAnUndoneLongPoisonDoesNotLengthenTheShortOne(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	short, long := r.needle(t, "1 minuto"), r.needle(t, "1 hora")
	e := r.fight(t)
	r.prick(t, short)
	r.prick(t, long)
	r.armed.undoLast(t, e)
	r.endCombat(t, e)
	r.wantRowsHeld(t, "after the fight", r.toren.GetId(), poisonedKey, 0)
}

// sourcesOf is what the combatant stores of the sources of its conditions.
func (a *armed) sourcesOf(t *testing.T, label string) (out string) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT condition_sources::text FROM combatants WHERE id = $1`, a.id(t, label)).Scan(&out); err != nil {
		t.Fatalf("read the sources of %s: %v", label, err)
	}
	return out
}

// The long poison is taken off while an effect still gives the condition: a short source that gives it again is short.
func TestALongNoteEndsWhenTheConditionStopsStandingByItself(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	long, short := r.needle(t, "1 hora"), r.needle(t, "1 minuto")
	e := r.fight(t)
	r.prick(t, long)
	r.setConditions(t, e, "Toren")
	r.catalogEffect(t, e, poisonedKey, "Toren", "") // poisoned again, by an effect
	r.prick(t, short)
	if got := r.sourcesOf(t, "Toren"); got != "[]" {
		t.Errorf("Toren stores %s, want no note", got)
	}
}

// The same for the source of a fear: ended, it does not come back with the next one while an effect frightens.
func TestAnEndedFearGivenAgainWhileAnEffectGivesItHasNoOldSource(t *testing.T) {
	t.Parallel()
	a, e, mummy := creatureFight(t, false, "monster:mummy", false)
	a.frightenedBy(t, e, "Toren", "Goblin")
	a.setConditions(t, e, "Toren")
	a.mustAddEffect(t, a.get(t, a.master), fearEffect, []string{"Toren"}, func(r *playv1.AddLastingEffectRequest) { r.CasterId = a.id(t, "Goblin") })
	a.h.roller.queue(1)
	a.mustUseAction(t, a.master, e, mummy, "monster:mummy#dreadful-glare", []string{"Toren"})
	got := a.sourcesOf(t, "Toren")
	if strings.Contains(got, a.id(t, "Goblin")) || !strings.Contains(got, a.id(t, mummy)) {
		t.Errorf("Toren stores %s, want the mummy alone", got)
	}
}
