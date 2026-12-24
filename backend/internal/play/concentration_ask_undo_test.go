package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The undo comparison of the save the master asks. These need the database.

// answeredWindow is the row the undo of an ask that rolled at once leaves: an answered window stays answered, and no
// read lists it.
func answeredWindow(trigger ...string) undoDelta {
	var delta undoDelta
	for _, l := range []string{
		"closed_reason=<nil>", "encounter_id=#", "group_id=#", "hold_id=<nil>", "kind=concentration_save",
		"outcome.by_master=true", "outcome.used=true", "pending_damage_id=<nil>", "reactor_id=#", "status=answered", "step=1",
	} {
		delta = append(delta, "+ db/reaction_windows[#]."+l)
	}
	for _, l := range trigger {
		delta = append(delta, "+ db/reaction_windows[#].trigger."+l)
	}
	return delta
}

func (a *armed) askRun(t *testing.T, w *undoWatch, e *playv1.Encounter, name, label string, want undoDelta) {
	t.Helper()
	w.run(t, name, want, func() {
		if _, err := a.askConcentration(t, a.master, e, label, 10, newKey()); err != nil {
			t.Fatalf("AskConcentrationSave() error = %v", err)
		}
	})
}

func TestUndoKindConcentrationSaveAskedWaiting(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Pensantus", webSpell)
	w := newUndoWatch(t, a)
	a.askRun(t, w, e, "an ask that waits", "Pensantus", closedWindow("concentration_save", "spell=spell:web", "asked=true", "taken=10", "target=#"))
}

func TestUndoKindConcentrationSaveAskedKept(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.concentrate(t, "Goblin", webSpell)
	w := newUndoWatch(t, a)
	a.h.roller.queue(20)
	a.askRun(t, w, e, "an ask rolled and kept", "Goblin", answeredWindow("spell=spell:web", "asked=true", "taken=10", "target=#"))
}

// The Goblin concentrates on a Heroism that is on Toren, with the temporary hit points it gave: the failed save ends both.
func TestUndoKindConcentrationSaveAskedFailedWithAnEffectAndTemporaryHitPoints(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	a.mustAddEffect(t, e, heroismSpell, []string{"Toren"}, withCaster(t, a, "Pensantus"))
	a.passTo(t, e, "Pensantus")
	e = a.passTo(t, e, "Toren")
	if got := a.vitals(t, a.toren).GetHitPointsTemporary(); got == 0 {
		t.Fatal("Heroism granted Toren no temporary hit points at the start of his turn")
	}
	// The effect and the concentration that holds it move to the Goblin, whose save the call rolls.
	for _, sql := range []string{
		`UPDATE combatant_states SET source_id = $2 WHERE source_id = $1`,
		`UPDATE combatants SET concentration_spell = NULL WHERE id = $1 AND $2::UUID IS NOT NULL`,
	} {
		if _, err := a.h.pool.Exec(t.Context(), sql, a.id(t, "Pensantus"), a.id(t, "Goblin")); err != nil {
			t.Fatalf("move Heroism to the Goblin: %v", err)
		}
	}
	a.concentrate(t, "Goblin", heroismSpell)
	w := newUndoWatch(t, a)
	a.h.roller.queue(1)
	a.askRun(t, w, e, "an ask that fails and ends an effect", "Goblin", answeredWindow("spell=spell:heroism", "asked=true", "taken=10", "target=#"))
}

func TestUndoKindConcentrationSaveAskedOfACreature(t *testing.T) {
	t.Parallel()
	a, e := resistFightWith(t, wolfKey, "", "Lobo")
	a.concentrate(t, "Lobo", webSpell)
	w := newUndoWatch(t, a)
	a.h.roller.queue(1)
	a.askRun(t, w, e, "an ask that a creature fails", "Lobo", answeredWindow("spell=spell:web", "asked=true", "taken=10", "target=#"))
}
