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
	u := turnUndoer{w: w, hidden: []string{hound.GetId(), name}}
	u.endAndUndo(t, "its turn given back")
	// End its turn, and go round until it is next.
	for range 12 {
		u.end(t)
		if u.now(t).GetCurrentCombatantId() == hound.GetId() {
			u.undo(t)
			u.endAndUndo(t, "the turn taken from it")
			return
		}
	}
	t.Fatal("the hidden creature's turn never came round")
}

// turnUndoer is the master of w ending turns and taking them back, with what no player may read.
type turnUndoer struct {
	w      *world
	hidden []string
}

func (u turnUndoer) now(t *testing.T) *playv1.Encounter {
	t.Helper()
	return must(u.w.master.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: u.w.campaign}))).GetEncounter()
}

func (u turnUndoer) end(t *testing.T) {
	t.Helper()
	cur := u.now(t)
	for _, c := range cur.GetCombatants() {
		if c.GetId() == cur.GetCurrentCombatantId() && c.GetDeathSaveDue() { // a downed character's turn waits for its save
			must(u.w.master.combat.RollDeathSave(t.Context(), rq(&playv1.RollDeathSaveRequest{
				CampaignId: u.w.campaign, EncounterId: cur.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollDeathSaveRequest_D20Face{D20Face: 15},
			})))
		}
	}
	must(u.w.master.combat.EndTurn(t.Context(), rq(&playv1.EndTurnRequest{CampaignId: u.w.campaign, EncounterId: u.w.encounter.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound()})))
}

// undo takes back the latest end of a turn, which the log must offer.
func (u turnUndoer) undo(t *testing.T) {
	t.Helper()
	log := must(u.w.master.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: u.w.campaign, EncounterId: u.w.encounter.GetId()})))
	if log.GetUndoableEventId() == "" {
		t.Fatal("the end of the turn is not offered")
	}
	must(u.w.master.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: u.w.campaign, EncounterId: u.w.encounter.GetId(), ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
}

// endAndUndo ends the turn and takes it back with the players listening, and reads what each of them got.
func (u turnUndoer) endAndUndo(t *testing.T, what string) {
	t.Helper()
	u.end(t)
	w := u.w
	listeners := []*streamWatcher{w.watchStream(w.ana), w.watchStream(w.caio)}
	u.undo(t)
	w.settle(listeners...)
	for _, p := range []*person{w.ana, w.caio} {
		u.wantNotRead(t, what, p)
	}
	for _, l := range listeners {
		l.mu.Lock()
		for _, ev := range l.events {
			requireClean(t, "a player's stream", what, jsonOf(ev), u.hidden)
		}
		l.mu.Unlock()
	}
}

func (u turnUndoer) wantNotRead(t *testing.T, what string, p *person) {
	t.Helper()
	board := p.call(playv1connect.CombatServiceGetEncounterProcedure, &playv1.GetEncounterRequest{CampaignId: u.w.campaign})
	log := p.call(playv1connect.CombatServiceListCombatLogProcedure, &playv1.ListCombatLogRequest{CampaignId: u.w.campaign, EncounterId: u.w.encounter.GetId()})
	for _, body := range [][]byte{board.body, log.body} {
		for _, secret := range u.hidden {
			if bytes.Contains(body, []byte(secret)) {
				t.Errorf("%s: %s reads the hidden creature: %s", what, p.name, body)
			}
		}
	}
}
