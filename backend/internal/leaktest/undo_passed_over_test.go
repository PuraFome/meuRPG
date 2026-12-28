package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The master undoes the action before he hid a creature: the creature stays hidden from the players, and none of them
// is offered an undo (RN-10).
func TestAnUndoPastAHiddenCreatureShowsThePlayersNothingOfIt(t *testing.T) {
	w := newWorld(t)
	name := w.secrets.public("undo-hidden-name")
	hound := w.monsterOnTurn("monster:hell-hound", name, false)
	m, e := w.master, w.encounter.GetId()
	w.seenByAna(hound) // before the damage, which stays the last action
	must(m.combat.AdjustCombatantHitPoints(t.Context(), rq(&playv1.AdjustCombatantHitPointsRequest{
		CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(),
		Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1},
	})))
	board := &playv1.GetEncounterRequest{CampaignId: w.campaign}
	if r := w.ana.call(playv1connect.CombatServiceGetEncounterProcedure, board); !bytes.Contains(r.body, []byte(hound.GetId())) {
		t.Fatalf("Ana does not read the hound before it is hidden: the rest proves nothing")
	}
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Hidden: true})))
	list := &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e}
	log := must(m.combat.ListCombatLog(t.Context(), rq(list)))
	must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: e, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
	for _, p := range []*person{w.ana, w.caio} {
		r := p.call(playv1connect.CombatServiceGetEncounterProcedure, board)
		if !r.ok() || bytes.Contains(r.body, []byte(hound.GetId())) || bytes.Contains(r.body, []byte(name)) {
			t.Errorf("%s reads the hidden creature after the undo: %d %s", p.name, r.status, r.body)
		}
		lines := p.call(playv1connect.CombatServiceListCombatLogProcedure, list)
		if !lines.ok() || bytes.Contains(lines.body, []byte(hound.GetId())) || bytes.Contains(lines.body, []byte(name)) {
			t.Errorf("%s reads a line of the hidden creature after the undo: %d %s", p.name, lines.status, lines.body)
		}
		if got := must(p.combat.ListCombatLog(t.Context(), rq(list))).GetUndoableEventId(); got != "" {
			t.Errorf("%s: the log offers to undo %s", p.name, got)
		}
	}
}
