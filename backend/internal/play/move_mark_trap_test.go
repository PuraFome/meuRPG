package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A marked move that walks into a trap (#868): the mark and its damage belong to the move, not to the firing. Only a
// player's character or its creature springs a trap, so the marked one is Pensantus. These tests need the database.

// markedCave is the cave with a pit on (col, row) where Toren's cantrip has marked Pensantus and it is Pensantus's turn.
func markedCave(t *testing.T, col, row int) (*trapRig, *playv1.Encounter) {
	t.Helper()
	c := newCaveFrom(t, func(a *armed) { markHeroes(t, a, 5) })
	r := newTrapRigOn(t, c)
	r.trap(t, "Fosso Dourado", col, row, pit("1d6"))
	e := r.fight(t)
	hit := r.mustAttack(t, r.caio, e, "Toren", markRow, "Pensantus", d20(15)).GetPendingDamage()
	r.mustDamage(t, r.caio, e, hit.GetId(), typedDamage(1))                      // the least: Pensantus stays up
	if _, err := r.armed.settle(t, r.master, e, hit.GetId(), true); err != nil { // a player's character waits for the master
		t.Fatalf("ApplyPendingDamage(the hit) error = %v", err)
	}
	e = r.passTo(t, e, "Pensantus")
	r.wantEffects(t, e, "before the move", "Pensantus", emberKey, 1)
	return r, e
}

// wantSprung checks the pit fired and the mark left Pensantus with its damage open.
func (r *trapRig) wantSprung(t *testing.T, e *playv1.Encounter, when string) []*playv1.PendingDamage {
	t.Helper()
	if n := r.eventCount(t, eventTrapTriggered); n != 1 {
		t.Fatalf("%s: trap firings = %d, want the pit to have fired", when, n)
	}
	r.wantEffects(t, e, when, "Pensantus", emberKey, 0)
	return r.wantWaiting(t, r.caio, e, "Toren", when, 1)
}

// wantUndoOfFiringThenMove takes back the firing, which keeps the mark spent and its damage open, then the movement
// before it, which gives the mark back and takes the damage.
func (r *trapRig) wantUndoOfFiringThenMove(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	r.undoLast(t)
	r.wantEffects(t, e, "after the undo of the firing", "Pensantus", emberKey, 0)
	r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the firing", 1)
	r.undoLast(t)
	r.wantEffects(t, e, "after the undo of the movement", "Pensantus", emberKey, 1)
	r.wantWaiting(t, r.caio, e, "Toren", "after the undo of the movement", 0)
}

func TestTheUndoOfAMarkedMoveThatSpringsATrapTakesTheDamageWithTheMove(t *testing.T) {
	t.Parallel()
	for name, rolled := range map[string]bool{"the damage open": false, "the damage rolled": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, e := markedCave(t, 7, 8)
			r.h.roller.queue(4)
			// Its own player's walk from (5,8), over the pit on (7,8).
			if _, err := r.move(t, r.ana, "Pensantus", 8, 8); err != nil {
				t.Fatalf("the walk into the pit: %v", err)
			}
			got := r.wantSprung(t, e, "after the move")
			if rolled {
				r.mustDamage(t, r.caio, e, got[0].GetId(), typedDamage(5))
				r.undoLast(t) // the roll: the damage waits again
			}
			r.wantUndoOfFiringThenMove(t, e)
		})
	}
}

// A marked rider that gets off onto a trap: the firing's undo leaves the mark spent and the damage open, and the
// dismount's undo gives the mark back.
func TestTheUndoOfAMarkedDismountIntoATrapTakesTheDamageWithTheDismount(t *testing.T) {
	t.Parallel()
	r, e := markedCave(t, 7, 8)
	r.mustMove(t, r.master, "Goblin 1", 6, 8)
	r.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = 6, grid_row = 8 WHERE id = $2`, r.id(t, "Goblin 1"), r.id(t, "Pensantus"))

	r.h.roller.queue(4)
	if _, err := r.dismountAs(t, r.ana, "Pensantus", 7, 8); err != nil {
		t.Fatalf("the dismount into the pit: %v", err)
	}
	r.wantSprung(t, e, "after the dismount")
	r.wantUndoOfFiringThenMove(t, e)
}
