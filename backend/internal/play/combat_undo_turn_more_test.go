package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An end of turn that also wrote what its undo does not give back, by the settling of the change, is not offered.
func TestUndoTurnEnd_NotOfferedWhenTheSettlingWrote(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T){
		"the exhaustion of a creature's Frenzy":    aCreaturesFrenzyEndsWithTheTurn,
		"another combatant's held roll goes stale": anotherHeldRollGoesStale,
		"an offer nobody can answer is skipped":    anOfferGoesDead,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

// No RPC makes a creature rage: the state row is written as a frenzied rage's.
func aCreaturesFrenzyEndsWithTheTurn(t *testing.T) {
	t.Helper()
	a, e := turnsFight(t)
	a.passTo(t, e, "Goblin")
	a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, source_id, started_round, amount, ends_round, created_at) VALUES ($1, $2, $3, $2, 1, 2, 10, now())`,
		e.GetId(), a.id(t, "Goblin"), stateRage)
	a.mustEndTurn(t, a.master, e)
	a.wantWritten(t, `SELECT count(*) FROM combatants WHERE exhaustion_level = 1`)
	wantUnmarkedEnd(t, a)
	wantEndNotOffered(t, a, e)
}

// Brisa asks about a reaction on Pensantus' turn, and the question is of no use once her own turn begins.
func anotherHeldRollGoesStale(t *testing.T) {
	t.Helper()
	a, e := brisaFight(t, true)
	a.mustEndTurn(t, a.master, e)
	e = a.passTo(t, e, "Pensantus")
	a.h.roller.queue(4)
	if _, err := a.attack(t, a.bia, e, "Brisa", maceKey, "Goblin", func(r *playv1.RollAttackRequest) {
		inAppRoll(r)
		r.AsReaction = true
	}); err != nil {
		t.Fatalf("the reaction that holds: error = %v", err)
	}
	a.wantWritten(t, `SELECT count(*) FROM inspiration_holds`)
	a.mustEndTurn(t, a.master, e)
	if got := current(a.get(t, a.master)); got != "Brisa" {
		t.Fatalf("current = %q, want Brisa", got)
	}
	wantUnmarkedEnd(t, a)
	wantEndNotOffered(t, a, e)
}

// Goblin 1 has an offer on Toren, who still acts, and no reaction left (written by hand) when Brisa's part ends.
func anOfferGoesDead(t *testing.T) {
	t.Helper()
	a, e := jointFight(t, false)
	if _, err := a.offer(t, a.master, e, "Toren", "Goblin 1"); err != nil {
		t.Fatalf("OfferOpportunity() error = %v", err)
	}
	a.execSQL(t, `UPDATE combatants SET reaction_used = true WHERE id = $1`, a.id(t, "Goblin 1"))
	if _, err := a.endPart(t, a.master, e, "Brisa"); err != nil {
		t.Fatalf("EndTurn(Brisa's part) error = %v", err)
	}
	a.wantWritten(t, `SELECT count(*) FROM opportunity_offers WHERE state = 'skipped'`)
	wantUnmarkedEnd(t, a)
	wantEndNotOffered(t, a, e)
}

func TestUndoTurnEnd_TwoEndsGoBackOneByOne(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	w := newUndoWatch(t, a)
	first := w.picture(t)
	a.mustEndTurn(t, a.master, e)
	second := w.picture(t)
	a.mustEndTurn(t, a.master, e)
	for i, want := range [][]string{second, first} {
		if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
			t.Fatalf("UndoLastAction(%d) error = %v", i+1, err)
		}
		if d := difference(want, w.picture(t)); len(d) != 0 {
			t.Errorf("after undo %d the picture differs: %v", i+1, d)
		}
	}
}

// The lines an end of turn wrote go back with it, but a dropped damage's, which has its own undo.
func TestUndoTurnEnd_TheLinesGoBackButADroppedDamages(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	a.h.roller.queue(19)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", inAppRoll)
	a.effectEnding(t, e, "Toren", "end_of_turn")
	a.mustEndTurnDiscarding(t, e)
	a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'lasting_effect_ended'`)
	if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	for query, want := range map[string]int{
		`SELECT count(*) FROM session_events l JOIN session_events u ON u.kind = 'action_undone' AND u.payload->'undone_also' ? l.id::text WHERE l.kind = 'lasting_effect_ended'`: 1,
		`SELECT count(*) FROM session_events l JOIN session_events u ON u.kind = 'action_undone' AND u.payload->'undone_also' ? l.id::text WHERE l.kind = 'damage_discarded'`:     0,
		`SELECT count(*) - count(DISTINCT id) FROM session_events, jsonb_array_elements_text(payload->'undone_also') id WHERE kind = 'action_undone'`:                             0,
	} {
		if got := a.countOf(t, query); got != want {
			t.Errorf("%s = %d, want %d", query, got, want)
		}
	}
}
