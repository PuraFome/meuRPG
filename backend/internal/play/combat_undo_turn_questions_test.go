package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a turn's end takes away the questions the next start opened and nobody answered.

// endsInto ends turns until the combatant of label is on turn, and returns the picture from before the last end.
func endsInto(t *testing.T, a *armed, e *playv1.Encounter, w *undoWatch, label string) []string {
	t.Helper()
	for range 12 {
		before := w.picture(t)
		a.mustEndTurn(t, a.master, e)
		if current(a.get(t, a.master)) == label {
			return before
		}
	}
	t.Fatalf("the turn never reached %s", label)
	return nil
}

// theLastEndGoesBack undoes the offered end, requires the picture from before it, and ends the turn again.
func theLastEndGoesBack(t *testing.T, a *armed, e *playv1.Encounter, w *undoWatch, before []string) {
	t.Helper()
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	if d := difference(before, w.picture(t)); len(d) != 0 {
		t.Errorf("after the undo the picture differs: %v", d)
	}
	if n := a.countOf(t, `SELECT count(*) - count(DISTINCT line) FROM session_events, jsonb_array_elements_text(payload->'undone_also') x(line) WHERE kind = 'action_undone'`); n != 0 {
		t.Errorf("%d lines were taken back twice", n)
	}
	a.mustEndTurnRaw(t, e)
}

func TestUndoTurnEnd_UnansweredQuestionsGoWithTheEnd(t *testing.T) {
	t.Parallel()
	t.Run("a feature's question at the start", func(t *testing.T) {
		t.Parallel()
		m := haloTable(t)
		e := m.fightHalo(t)
		w := newUndoWatch(t, m.armed)
		before := endsInto(t, m.armed, e, w, "Goblin")
		m.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`)
		theLastEndGoesBack(t, m.armed, e, w, before)
	})
	t.Run("a saving throw of an effect asked at the start", func(t *testing.T) {
		t.Parallel()
		a, e := turnsFight(t)
		a.effectEnding(t, e, "Goblin", "end_of_turn")
		a.execSQL(t, `UPDATE combatant_states SET combatant_id = $1, ends_round = 5, ends_phase = 'start_of_turn', start_save_ability = 'wisdom', save_dc = 13 WHERE kind = 'effect'`, a.id(t, "Pensantus"))
		a.execSQL(t, `UPDATE combatants SET effect_conditions = CASE WHEN id = $1 THEN ARRAY['condition:paralyzed'] ELSE '{}' END
			WHERE id = $1 OR id = $2`, a.id(t, "Pensantus"), a.id(t, "Goblin")) // as the rows moved by hand would leave them
		w := newUndoWatch(t, a)
		before := w.picture(t)
		a.mustEndTurnRaw(t, e)
		a.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`)
		theLastEndGoesBack(t, a, e, w, before)
	})
	t.Run("a saving throw of an effect asked at the end", func(t *testing.T) {
		t.Parallel()
		a := newCasters(t)
		e := a.holdTheGoblin(t)
		a.passTo(t, e, "Goblin")
		w := newUndoWatch(t, a)
		before := w.picture(t)
		a.mustEndTurnRaw(t, e)
		a.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`)
		theLastEndGoesBack(t, a, e, w, before)
	})
}

func TestUndoTurnEnd_AnAnsweredQuestionGoesBackFirst(t *testing.T) {
	t.Parallel()
	m := haloTable(t)
	e := m.fightHalo(t)
	w := newUndoWatch(t, m.armed)
	before := endsInto(t, m.armed, e, w, "Goblin")
	end := m.log(t, m.master, e).GetUndoableEventId()
	m.mustAnswer(t, m.ana, e, m.windowOf(t, m.master, kindFeature).GetId(), func(r *playv1.AnswerReactionRequest) {
		r.Answer = playv1.ReactionChoice_REACTION_CHOICE_PASS
	})
	answer := m.log(t, m.master, e).GetUndoableEventId()
	if answer == "" || answer == end {
		t.Fatalf("the log offers %q after the answer, want the answer", answer)
	}
	if err := m.undo(t, m.master, e, answer); err != nil {
		t.Fatalf("UndoLastAction(the answer) error = %v", err)
	}
	theLastEndGoesBack(t, m.armed, e, w, before)
}

// The answer to an effect's saving throw is taken back by itself, and then the end that asked it.
func TestUndoTurnEnd_AnAnsweredEffectSaveGoesBackFirst(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.holdTheGoblin(t)
	a.passTo(t, e, "Goblin")
	w := newUndoWatch(t, a)
	before := w.picture(t)
	a.mustEndTurnRaw(t, e)
	end := a.log(t, a.master, e).GetUndoableEventId()
	a.mustSave(t, a.master, e, effectSaveFace(1))
	if got := a.log(t, a.master, e).GetUndoableEventId(); got == "" || got == end {
		t.Fatalf("the log offers %q after the answer, want the answer", got)
	}
	a.undoLast(t, e)
	theLastEndGoesBack(t, a, e, w, before)
}
