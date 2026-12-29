package play

import (
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Each firing of a walk keeps only what it wrote of the conditions and of their sources. This test needs the database.

// One step of a frightened big creature into three traps: the second is a lasting second source of its poison, beside
// its fear. The undo of that firing puts both columns back, and the firings around it hold nothing of them.
// (Two traps share a square: the three enter the space in one step.)
func TestUndoOfTheSecondFiringGivesBackTheSourcesOfAFear(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.trap(t, "Abismo", 8, 7, pit("1d6"))
	r.trap(t, "Agulha", 8, 8, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Targets: rulesv1.TrapTargets_TRAP_TARGETS_MANUAL, Save: &rulesv1.TrapSaveEffect{
			Ability: rulesv1.Ability_ABILITY_CONSTITUTION, Dc: 15, AppliesTo: rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT,
			OnFail: &rulesv1.TrapOnFail{Condition: &rulesv1.TrapCondition{ConditionKey: poisonedKey, DurationPt: "1 hora"}},
			OnPass: rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE,
		}}
	})
	r.trap(t, "Cova", 8, 8, pit("1d6"))
	bigToren(t, r)
	e := r.get(t, r.master)
	r.frightenedBy(t, e, "Toren", "Goblin 1")
	r.catalogEffect(t, e, poisonedKey, "Toren", "") // so that the needle's poison is a second source, kept in own_conditions
	stored := func() [2]string {
		t.Helper()
		var own string
		if err := r.h.pool.QueryRow(t.Context(), `SELECT own_conditions::text FROM combatants WHERE id = $1`, r.id(t, "Toren")).Scan(&own); err != nil {
			t.Fatalf("read the conditions of Toren: %v", err)
		}
		return [2]string{own, r.sourcesOf(t, "Toren")}
	}
	before := stored()

	r.h.roller.queue(4, 1, 4)
	r.mustMove(t, r.caio, "Toren", 7, 7)
	poisoned := stored()
	if poisoned[0] == before[0] || poisoned[1] == before[1] {
		t.Fatalf("after the walk Toren stores %v, want both columns changed from %v", poisoned, before)
	}
	rows, err := r.h.pool.Query(t.Context(), `SELECT payload ? 'own_before', payload ? 'sources_before' FROM session_events WHERE kind = $1 ORDER BY seq`, eventTrapTriggered)
	if err != nil {
		t.Fatalf("read the firings: %v", err)
	}
	defer rows.Close()
	var held [][2]bool
	for rows.Next() {
		var h [2]bool
		if err := rows.Scan(&h[0], &h[1]); err != nil {
			t.Fatalf("scan a firing: %v", err)
		}
		held = append(held, h)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the firings: %v", err)
	}
	if want := [][2]bool{{false, false}, {true, true}, {false, false}}; !slices.Equal(held, want) {
		t.Errorf("the firings hold own_before and sources_before as %v, want %v", held, want)
	}

	r.undoLast(t) // the third firing
	if got := stored(); got != poisoned {
		t.Errorf("after the third firing's undo Toren stores %v, want %v", got, poisoned)
	}
	r.undoLast(t) // the second
	if got := stored(); got != before {
		t.Errorf("after the second firing's undo Toren stores %v, want %v", got, before)
	}
}
