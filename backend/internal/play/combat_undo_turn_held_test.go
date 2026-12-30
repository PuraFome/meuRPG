package play

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a turn's end and the rolls that wait for a question: one the end asked for, and one it dropped.

// A saving throw the end asked, rolled with the Inspiration and waiting for Lucky: the undo takes the roll away with its
// save, the Inspiration goes back to the character and no refund stays asked; the next end asks the save again.
func TestUndoTurnEnd_AWaitingRollOfTheSaveItAskedGoesWithTheEnd(t *testing.T) {
	t.Parallel()
	a := fighterTable(t, "race:halfling")
	e := a.closeFight(t)
	f := favorFightOf(t, a, e)
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, a.rounds(t, 10, "Toren"))
	a.passTo(t, e, "Toren")
	f.give(t, a.toren)
	w := newUndoWatch(t, a)
	before := w.picture(t)
	a.mustEndTurnRaw(t, e)
	window := a.windowOf(t, a.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if window == nil {
		t.Fatalf("Toren's windows = %v, want the save of Hold Person", a.windows(t, a.caio))
	}
	a.h.roller.queue(1, 1)
	if _, err := a.rollEffectSave(t, a.caio, e, window.GetId(), func(r *playv1.RollEffectSaveRequest) {
		r.Roll, r.SpendFavor = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}, true
	}); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	a.wantWritten(t, `SELECT count(*) FROM inspiration_holds WHERE kind = 'effect_save' AND lucky_index IS NOT NULL AND answer_key IS NULL AND favor_spent`)
	if n := f.rows(t); n != 0 {
		t.Fatalf("Inspiration rows = %d while the question waits, want it spent", n)
	}
	a.execSQL(t, `WITH p AS (INSERT INTO favor_refund_prompts (campaign_id, game_session_id, character_id, roll_label_pt, hidden_sources)
		SELECT campaign_id, $1, character_id, 'Salvaguarda', '{}' FROM inspiration_holds RETURNING id) UPDATE inspiration_holds SET favor_prompt_id = p.id FROM p`, f.sessionID)

	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	// The Inspiration comes back as a row of its own (no grantor), and the closed refund question stays as a row.
	rest := slices.DeleteFunc(difference(before, w.picture(t)), func(l string) bool {
		return strings.Contains(l, "db/character_favor[") || strings.Contains(l, "db/favor_refund_prompts[")
	})
	if len(rest) != 0 {
		t.Errorf("after the undo the picture differs: %v", rest)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM inspiration_holds`:                          0,
		`SELECT count(*) FROM reaction_windows WHERE status = 'open'`:     0,
		`SELECT count(*) FROM favor_refund_prompts WHERE status = 'open'`: 0,
		`SELECT count(*) FROM favor_refund_prompts`:                       1,
		`SELECT count(*) FROM combatant_states WHERE kind = 'effect'`:     1,
	} {
		if got := a.countOf(t, query); got != want {
			t.Errorf("%s = %d, want %d", query, got, want)
		}
	}
	if n := f.rows(t); n != 1 {
		t.Errorf("Inspiration rows = %d after the undo, want the one that was spent back", n)
	}
	a.mustEndTurnRaw(t, e)
	a.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open' AND kind = 'effect_save'`)
}
