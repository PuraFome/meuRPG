package play

import "testing"

// A big creature that walks past a trap which only a far square of its step touches fires it once, stops at that step
// and the log has one line of the trap.
func TestSpaceAWalkPastATrapOnAFarSquareStopsThereAndFiresOnce(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.trap(t, "Fosso Dourado", 9, 8, pit("1d6"))
	r.spaceFight(t)
	r.execSQL(t, `UPDATE combatants SET size = 'large' WHERE id = $1`, r.id(t, "Toren"))
	r.h.roller.queue(4)
	if _, err := r.moveResult(t, r.caio, "Toren", 11, 7); err != nil {
		t.Fatalf("MoveCombatant() error = %v", err)
	}
	var col, row int32
	if err := r.h.pool.QueryRow(t.Context(), `SELECT grid_col, grid_row FROM combatants WHERE id = $1`, r.id(t, "Toren")).Scan(&col, &row); err != nil {
		t.Fatalf("read the mover: %v", err)
	}
	if col != 8 || row != 7 {
		t.Errorf("the mover stopped at (%d, %d), want (8, 7)", col, row)
	}
	if n := len(r.trapDamages(t)); n != 1 {
		t.Errorf("trap damages = %d, want one", n)
	}
	lines := 0
	for _, round := range r.log(t, r.master, r.get(t, r.master)).GetRounds() {
		for _, e := range round.GetEntries() {
			if e.GetTrap() != nil {
				lines++
			}
		}
	}
	if lines != 1 {
		t.Errorf("trap lines in the log = %d, want one", lines)
	}
}
