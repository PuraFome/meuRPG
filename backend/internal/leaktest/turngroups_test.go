package leaktest

import "testing"

// A player is told the shared turns that hold the party before they run (RN-20): a creature they do not see changes
// nothing of what they read, whatever its total.

// groupRead puts Toren and the caster at one total and the hidden dragon at dragon, with the seen creature on turn first,
// and reads what everyone is told while the shared turn has not run.
func groupRead(t *testing.T, dragon int) map[string]string {
	t.Helper()
	q := newQuietSaveTable(t, true)
	seen := q.seenNPC(t)
	// The seen creature is on turn from the start: which turns passed before is the app's dice, and the log would tell it.
	// The dragon, when it is tied, stands between the two characters.
	for i, c := range []struct {
		id     string
		total  int
		onTurn string
	}{{seen, 50, "acting"}, {q.caster, 30, "idle"}, {q.dragon, dragon, "idle"}, {q.toren, 30, "idle"}} {
		if _, err := q.w.pool.Exec(t.Context(), `UPDATE combatants SET initiative = $2, order_index = (100 - $2) * 10 + $3, turn_state = $4 WHERE id = $1`, c.id, c.total, i, c.onTurn); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.w.pool.Exec(t.Context(), `UPDATE encounters SET current_combatant_id = $2 WHERE id = $1`, q.encounter, seen); err != nil {
		t.Fatal(err)
	}
	q.unsee(t, false)
	for _, p := range []*person{q.w.ana, q.w.caio} {
		groups := p.currentEncounter(q.w).GetSharedTurnGroups()
		if len(groups) != 1 || len(groups[0].GetCombatantIds()) != 2 {
			t.Fatalf("%s reads the shared turns %v, want the one of the two characters", p.name, groups)
		}
	}
	return q.reads(t)
}

func TestRN10_AHiddenCreatureChangesNoSharedTurnBeforeItRuns(t *testing.T) {
	for name, tc := range map[string]struct{ here, there int }{
		"tied with the characters or not": {here: 30, there: 5},
		"its total":                       {here: 40, there: 20},
	} {
		t.Run(name, func(t *testing.T) {
			sameReads(t, groupRead(t, tc.there), groupRead(t, tc.here), "before the shared turn runs")
		})
	}
}
