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
