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

// A dropped roll restarts the wait of its roller's readied question and pending offer; the undo of the end gives both the
// times they had.
func TestUndoTurnEnd_TheWaitsADroppedRollRestartedGetTheirTimesBack(t *testing.T) {
	t.Parallel()
	f := newHalflingFavorFight(t)
	turnQuestions[0].ask(t, f)
	// The goblin shares the turn and still acts, so its offer goes on waiting as Toren's part ends.
	f.execSQL(t, `UPDATE combatants SET turn_state = 'acting' WHERE id = $1`, f.id(t, "Goblin"))
	// Quiet: the readied question does not hold the turn's end.
	f.execSQL(t, `WITH r AS (INSERT INTO readied_actions (encounter_id, combatant_id, round, trigger_text, kind, action_key, created_at)
		VALUES ($1, $2, 1, 'Quando o goblin se mexer', 'other', 'standard:dodge', '2020-01-02 03:04:05+00') RETURNING id)
		INSERT INTO reaction_windows (encounter_id, group_id, kind, reactor_id, trigger, created_at)
		SELECT $1, gen_random_uuid(), 'readied', $2, jsonb_build_object('quiet', true, 'readied', r.id), '2020-01-02 03:04:05+00' FROM r`, f.e.GetId(), f.id(t, "Toren"))
	f.execSQL(t, `INSERT INTO opportunity_offers (encounter_id, move_id, mover_id, reactor_id, left_col, left_row, created_at, answered_at)
		VALUES ($1, gen_random_uuid(), $2, $3, 4, 3, '2020-01-02 03:04:05+00', '2020-01-02 03:04:06+00')`, f.e.GetId(), f.id(t, "Goblin"), f.id(t, "Toren"))
	const (
		window = `SELECT count(*) FROM reaction_windows WHERE kind = 'readied' AND status = 'open' AND created_at `
		offer  = `SELECT count(*) FROM opportunity_offers WHERE state = 'pending' AND answered_at `
	)

	if err := f.endTurnOfToren(t, f.master, newKey()); err != nil {
		t.Fatalf("the master's EndTurn() error = %v", err)
	}
	f.wantWritten(t, window+`<> '2020-01-02 03:04:05+00'`)
	f.wantWritten(t, offer+`<> '2020-01-02 03:04:06+00'`)
	if err := f.undo(t, f.master, f.e, f.log(t, f.master, f.e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	for _, query := range []string{window + `= '2020-01-02 03:04:05+00'`, offer + `= '2020-01-02 03:04:06+00'`} {
		if n := f.countOf(t, query); n != 1 {
			t.Errorf("%s = %d, want 1", query, n)
		}
	}
}

// The roll the undo writes again is told to those who read its question, the master and the roller's player, and to no
// other player.
func TestUndoTurnEnd_TheRollWrittenAgainIsToldToWhoReadsIt(t *testing.T) {
	t.Parallel()
	f := newHalflingFavorFight(t)
	turnQuestions[0].ask(t, f)
	if err := f.endTurnOfToren(t, f.master, newKey()); err != nil {
		t.Fatalf("the master's EndTurn() error = %v", err)
	}
	f.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended' AND payload->'turn' ? 'rolls'`)
	undoable := f.log(t, f.master, f.e).GetUndoableEventId()
	streams := f.listen(t)
	if err := f.undo(t, f.master, f.e, undoable); err != nil {
		t.Fatalf("UndoLastAction(the end) error = %v", err)
	}
	heard := f.heard(t, streams)
	f.wantWritten(t, `SELECT count(*) FROM inspiration_holds`)
	for name, want := range map[string]int{"master": 1, "caio": 1, "ana": 0, "bia": 0} {
		_, after, _ := strings.Cut(heard, name+"[")
		got, _, _ := strings.Cut(after, "]")
		if n := strings.Count(got, "HeldRollsChanged"); n != want {
			t.Errorf("%s heard %d hints of the held rolls, want %d (heard %s)", name, n, want, heard)
		}
	}
}
