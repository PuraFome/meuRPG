package play

import "testing"

// A marked move that walks into a trap (#868): the mark and its damage belong to the move, not to the firing. These
// tests need the database.

func TestTheUndoOfAMarkedMoveThatSpringsATrapTakesTheDamageWithTheMove(t *testing.T) {
	t.Parallel()
	for name, rolled := range map[string]bool{"the damage open": false, "the damage rolled": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCaveFrom(t, func(a *armed) { markHeroes(t, a, 5) })
			r := newTrapRigOn(t, c)
			r.trap(t, "Fosso Dourado", 11, 7, pit("1d6"))
			e := r.fight(t)
			r.mustMove(t, r.master, "Capitão Goblin", 7, 7)
			r.markHit(t, r.caio, e, "Toren", "Capitão Goblin")
			r.mustMove(t, r.master, "Capitão Goblin", 9, 7) // out of everybody's reach
			e = r.passTo(t, e, "Capitão Goblin")

			r.h.roller.queue(4)
			// Its own walk, not a forced move: 15 ft along row 7, over the pit on (11,7).
			if _, err := r.move(t, r.master, "Capitão Goblin", 12, 7); err != nil {
				t.Fatalf("the walk into the pit: %v", err)
			}
			if n := r.eventCount(t, eventTrapTriggered); n != 1 {
				t.Fatalf("trap firings = %d, want the pit to have fired", n)
			}
			got := r.wantWaiting(t, r.caio, e, "Toren", "after the move", 1)
			if rolled {
				r.mustDamage(t, r.caio, e, got[0].GetId(), typedDamage(5))
				r.undoLast(t) // the roll: the damage waits again
			}
			r.undoLast(t) // the firing: the move stands, so the mark stays spent and its damage open
			r.wantEffects(t, e, "after the undo of the firing", "Capitão Goblin", emberKey, 0)
			r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the firing", 1)
			r.undoLast(t) // the move: the mark is back and the damage gone
			r.wantEffects(t, e, "after the undo of the move", "Capitão Goblin", emberKey, 1)
			r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the move", 0)
		})
	}
}

// A marked rider that gets off onto a trap: the firing's undo leaves the mark spent and the damage open, and the
// dismount's undo gives the mark back.
func TestTheUndoOfAMarkedDismountIntoATrapTakesTheDamageWithTheDismount(t *testing.T) {
	t.Parallel()
	c := newCaveFrom(t, func(a *armed) { markHeroes(t, a, 5) })
	r := newTrapRigOn(t, c)
	r.trap(t, "Fosso Dourado", 11, 7, pit("1d6"))
	e := r.fight(t)
	r.mustMove(t, r.master, "Capitão Goblin", 7, 7)
	r.markHit(t, r.caio, e, "Toren", "Capitão Goblin")
	r.mustMove(t, r.master, "Goblin 1", 10, 7)
	r.mustMove(t, r.master, "Capitão Goblin", 9, 7)
	r.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = 10, grid_row = 7 WHERE id = $2`, r.id(t, "Goblin 1"), r.id(t, "Capitão Goblin"))
	e = r.passTo(t, e, "Capitão Goblin")

	r.h.roller.queue(4)
	if _, err := r.dismountAs(t, r.master, "Capitão Goblin", 11, 7); err != nil {
		t.Fatalf("the dismount into the pit: %v", err)
	}
	if n := r.eventCount(t, eventTrapTriggered); n != 1 {
		t.Fatalf("trap firings = %d, want the pit to have fired", n)
	}
	r.wantEffects(t, e, "after the dismount", "Capitão Goblin", emberKey, 0)
	r.wantWaiting(t, r.caio, e, "Toren", "after the dismount", 1)
	r.undoLast(t) // the firing
	r.wantEffects(t, e, "after the undo of the firing", "Capitão Goblin", emberKey, 0)
	r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the firing", 1)
	r.undoLast(t) // the dismount
	r.wantEffects(t, e, "after the undo of the dismount", "Capitão Goblin", emberKey, 1)
	r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the dismount", 0)
}
