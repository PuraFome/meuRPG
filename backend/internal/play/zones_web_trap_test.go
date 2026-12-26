package play

import (
	"slices"
	"testing"
)

// A creature that leaves a web onto a trap: the web lets go as part of the move, not of the trap's firing, so the two are
// undone one after the other (RN-22, RN-37).

// heldOverATrap has Toren inside the thin web, his save asked, with a trap armed at (12,7).
func heldOverATrap(t *testing.T) *trapRig {
	t.Helper()
	c, _ := webWalkCave(t)
	c.thinWeb(t)
	r := newTrapRigOn(t, c)
	r.trap(t, "Fosso", 12, 7, pit("1d6"))
	c.mustMove(t, c.master, "Toren", 15, 7)
	return r
}

// leaveAndUndo takes the creature out of the web with leave, which springs the trap, and undoes the trap alone, then what
// moved the creature; held says the creature is restrained again, else its save is asked again.
func (c *cave) leaveAndUndo(t *testing.T, label string, leave func(), held bool) {
	t.Helper()
	leave()
	c.wantWebbed(t, label, false)
	if left := c.leftLines(t); held && len(left) != 1 {
		t.Fatalf("lines of the end = %v, want one", left)
	}
	lines := len(c.leftLines(t))
	c.undoLast(t)
	c.wantWebbed(t, label, false)
	if got := c.leftLines(t); len(got) != lines {
		t.Errorf("lines of the end after the trap's undo = %v, want %d", got, lines)
	}
	c.undoLast(t)
	if got := c.leftLines(t); len(got) != 0 {
		t.Errorf("lines of the end after both undos = %v, want none", got)
	}
	if held {
		c.wantWebbed(t, label, true)
		if got := byLabel(t, c.get(t, c.master), label).GetConditions(); !slices.Contains(got, restrainedC) {
			t.Errorf("%s conditions = %v, want restrained", label, got)
		}
	}
}

func TestWebAndTrapUndoOfAMoveOut(t *testing.T) {
	t.Parallel()
	t.Run("walk, held", func(t *testing.T) {
		t.Parallel()
		r := heldOverATrap(t)
		r.rollTorenSave(t, 1)
		r.leaveAndUndo(t, "Toren", func() { r.mustMove(t, r.master, "Toren", 12, 7) }, true)
	})
	t.Run("walk, save open", func(t *testing.T) {
		t.Parallel()
		r := heldOverATrap(t)
		r.leaveAndUndo(t, "Toren", func() { r.mustMove(t, r.master, "Toren", 12, 7) }, false)
		r.rollTorenSave(t, 1)
		r.wantWebbed(t, "Toren", true)
	})
	t.Run("teleport, held", func(t *testing.T) {
		t.Parallel()
		c, _ := webWalkCave(t)
		c.thinWeb(t)
		r := newTrapRigOn(t, c)
		r.trap(t, "Fosso", 12, 8, pit("1d6"))
		c.nextTurnOf(t, "Pensantus")
		c.mustMove(t, c.master, "Pensantus", 15, 7)
		c.answerWeb(t, 1)
		c.leaveAndUndo(t, "Pensantus", func() {
			if _, err := c.misty(t, c.ana, at(12, 8)); err != nil {
				t.Fatalf("CastSpell(Misty Step) error = %v", err)
			}
		}, true)
	})
}
