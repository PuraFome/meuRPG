package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// passedOverMark is something the undo passes over.
type passedOverMark func(t *testing.T, a *armed, e *playv1.Encounter)

func hideTheGoblin(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	a.masterHides(t, e, "Goblin", true)
}

func coverTheGoblin(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantCover(t.Context(), connect.NewRequest(&playv1.SetCombatantCoverRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Cover: playv1.CoverDegree_COVER_DEGREE_HALF,
	})); err != nil {
		t.Fatalf("SetCombatantCover() error = %v", err)
	}
}

func adjustPensantus(t *testing.T, a *armed, _ *playv1.Encounter) {
	t.Helper()
	a.correct(t, a.pens, hpIs(3))
}

// wantClosedByLeaving hits the Goblin, takes Brisa out with the mark before or after that, and requires that the hit is
// not offered and that asking for it writes nothing.
func wantClosedByLeaving(t *testing.T, mark passedOverMark, after bool) {
	t.Helper()
	a, e, last := hitOnGoblin(t)
	if last == "" {
		t.Fatal("nothing to undo before the removal: the rest proves nothing")
	}
	if !after {
		mark(t, a, e)
	}
	a.removeFromCombat(t, e, "Brisa")
	if after {
		mark(t, a, e)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("undoable event = %q, want none", got)
	}
	const written = `SELECT (SELECT count(*) FROM session_events) + (SELECT count(*) FROM pending_damages)`
	before := a.countOf(t, written)
	wantBlockedBy(t, "the undo after the removal", a.undo(t, a.master, e, last), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO)
	if got := a.countOf(t, written); got != before {
		t.Errorf("rows after the refused undo = %d, want %d: nothing is written", got, before)
	}
}

// A player's character that leaves the running fight closes the way back, as any removal does: the action before it is
// not offered, also with what the undo passes over between them or after it.
func TestAPlayersCharacterLeavingClosesTheUndo(t *testing.T) {
	t.Parallel()
	marks := map[string]passedOverMark{"a creature hidden": hideTheGoblin, "a cover marked": coverTheGoblin, "an Ajustar": adjustPensantus}
	for name, mark := range marks {
		t.Run(name+" before the removal", func(t *testing.T) {
			t.Parallel()
			wantClosedByLeaving(t, mark, false)
		})
		t.Run(name+" after the removal", func(t *testing.T) {
			t.Parallel()
			wantClosedByLeaving(t, mark, true)
		})
	}
}

// An end of turn older than the removal is not offered. One after it is, and goes back whole: what the leaver had put on
// the fight, an area of its concentration among it, was gone before that end and is in nothing it kept.
func TestAnEndOfTurnGoesBackOnlyAfterACharacterLeft(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(20, 7), nil)
	c.wantWritten(t, `SELECT count(*) FROM spell_zones WHERE ended_at IS NULL`)
	e = c.mustEndTurn(t, c.master, e)
	older := c.log(t, c.master, e).GetUndoableEventId()
	if older == "" {
		t.Fatal("the end before the removal is not offered: the rest proves nothing")
	}
	c.armed.removeFromCombat(t, e, "Toren")
	if got := c.log(t, c.master, e).GetUndoableEventId(); got != "" {
		t.Errorf("undoable event after the removal = %q, want none", got)
	}
	wantBlockedBy(t, "the undo of the older end", c.undo(t, c.master, e, older), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO)
	if n := c.countOf(t, `SELECT count(*) FROM spell_zones WHERE ended_at IS NULL`); n != 0 {
		t.Errorf("areas after their caster left = %d, want none", n)
	}
	theEndGoesBack(t, c.armed, e, newUndoWatch(t, c.armed))
}
