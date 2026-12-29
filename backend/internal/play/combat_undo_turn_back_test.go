package play

import "testing"

// What the master's "Desfazer" of a turn's end also gives back.

func TestUndoTurnEnd_APassedOverOfferWaitsAgain(t *testing.T) {
	t.Parallel()
	a, e := theatreTable(t)
	if _, err := a.offer(t, a.master, e, current(a.get(t, a.master)), "Goblin"); err != nil {
		t.Fatalf("OfferOpportunity() error = %v", err)
	}
	w := newUndoWatch(t, a)
	theEndGoesBack(t, a, e, w)
	a.wantWritten(t, `SELECT count(*) FROM opportunity_offers WHERE state = 'pending'`)
}
