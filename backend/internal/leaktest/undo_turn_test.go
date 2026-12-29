package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The master ends a turn and takes it back, with a hidden creature whose turn is given back and one whose turn is taken
// from it again: no player reads a name, an ID or a line of it (RN-10).
func TestAnUndoOfATurnsEndTellsThePlayersNothingOfAHiddenCreature(t *testing.T) {
	w := newWorld(t)
	name := w.secrets.marker("undo-turn-name")
	hound := w.monsterOnTurn("monster:hell-hound", name, true)
	m, e := w.master, w.encounter.GetId()
	board := &playv1.GetEncounterRequest{CampaignId: w.campaign}
	list := &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e}
	now := func() *playv1.Encounter { return must(m.combat.GetEncounter(t.Context(), rq(board))).GetEncounter() }
	endAndUndo := func(what string) {
		cur := now()
		must(m.combat.EndTurn(t.Context(), rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e, IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
		listeners := []*streamWatcher{w.watchStream(w.ana), w.watchStream(w.caio)}
		log := must(m.combat.ListCombatLog(t.Context(), rq(list)))
		if log.GetUndoableEventId() == "" {
			t.Fatalf("%s: the end of the turn is not offered", what)
		}
		must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: e, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
		w.settle(listeners...)
		for _, p := range []*person{w.ana, w.caio} {
			r := p.call(playv1connect.CombatServiceGetEncounterProcedure, board)
			lines := p.call(playv1connect.CombatServiceListCombatLogProcedure, list)
			for _, body := range [][]byte{r.body, lines.body} {
				if bytes.Contains(body, []byte(hound.GetId())) || bytes.Contains(body, []byte(name)) {
					t.Errorf("%s: %s reads the hidden creature: %s", what, p.name, body)
				}
			}
		}
		for _, l := range listeners {
			l.mu.Lock()
			for _, ev := range l.events {
				requireClean(t, "a player's stream", what, jsonOf(ev), []string{hound.GetId(), name})
			}
			l.mu.Unlock()
		}
	}
	endAndUndo("its turn given back")
	// End its turn, and go round until it is next.
	for range 12 {
		cur := now()
		before := cur.GetCurrentCombatantId()
		must(m.combat.EndTurn(t.Context(), rq(&playv1.EndTurnRequest{CampaignId: w.campaign, EncounterId: e, IdempotencyKey: newKey(), ExpectedCombatantId: before, ExpectedRound: cur.GetRound()})))
		if now().GetCurrentCombatantId() == hound.GetId() {
			must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{
				CampaignId: w.campaign, EncounterId: e,
				ExpectedEventId: must(m.combat.ListCombatLog(t.Context(), rq(list))).GetUndoableEventId(), IdempotencyKey: newKey(),
			})))
			endAndUndo("the turn taken from it")
			return
		}
	}
	t.Fatal("the hidden creature's turn never came round")
}
