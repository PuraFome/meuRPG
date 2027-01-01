package leaktest

import "testing"

// A player is told the shared turns that hold the party before they run (RN-20): a creature they do not see changes
// nothing of what they read, whatever its total.

// groupRead puts Toren and the caster at one total and the hidden dragon at dragon, passes to the seen creature, which
// comes first, and reads what everyone is told while the shared turn has not run.
func groupRead(t *testing.T, dragon int) map[string]string {
	t.Helper()
	q := newQuietSaveTable(t, true)
	seen := q.seenNPC(t)
	q.orderTurns(t, map[string]int{seen: 50, q.caster: 30, q.toren: 30, q.dragon: dragon})
	q.unsee(t, false)
	q.passTurns(t, seen)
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
