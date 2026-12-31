package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The step the master's undo takes back names creatures by id: no player reads it, on the hidden creature's turn or on their
// own (RN-10).
func TestNoPlayerReadsTheStepTheUndoTakesBack(t *testing.T) {
	for name, onAPlayersTurn := range map[string]bool{"on the creature's turn": false, "on a player's turn": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			hound := w.monsterOnTurn("monster:hell-hound", w.secrets.marker("undo-step-name"), true)
			m, e := w.master, w.encounter.GetId()
			if onAPlayersTurn {
				w.endTurnsUntilOn(w.combatant(w.pens).GetId())
			}
			must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
				CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Col: 13, Row: 13, Forced: true,
			})))
			list := &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e}
			step := must(m.combat.ListCombatLog(t.Context(), rq(list))).GetUndoStep()
			if step.GetKind() != playv1.UndoStepKind_UNDO_STEP_KIND_MOVE || step.GetActorCombatantId() != hound.GetId() {
				t.Fatalf("the master reads %v, want the hidden creature's move: the rest proves nothing", step)
			}
			for _, p := range []*person{w.ana, w.caio} {
				if got := must(p.combat.ListCombatLog(t.Context(), rq(list))).GetUndoStep(); got != nil {
					t.Errorf("%s reads the step %v", p.name, got)
				}
			}
		})
	}
}

// endTurnsUntilOn ends turns, as the master, until the combatant is on turn.
func (w *world) endTurnsUntilOn(combatantID string) {
	w.t.Helper()
	for range 40 {
		cur := must(w.master.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		if cur.GetCurrentCombatantId() == combatantID {
			return
		}
		must(w.master.combat.EndTurn(w.t.Context(), rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: cur.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound(), DiscardPendingDamage: true})))
	}
	w.t.Fatalf("the turn of %s never came", combatantID)
}
