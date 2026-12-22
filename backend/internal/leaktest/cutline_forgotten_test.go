package leaktest

import (
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The end of the wait of a cut line, when the roll's question is forgotten (the master ends the skeleton's turn), is a secret event
// that only the master's log reads. No player's log, delta, last_seq or stream tells it was written: their log is the same message
// before and after, the delta from the number they held brings nothing, and the master's ended line is in no read of theirs.

// endedCut is the piece of the master's line, waiting or ended, that no player reads.
const endedCut = "subtraído do ataque de"

func TestTheDropOfACutQuestionReachesNoPlayer(t *testing.T) {
	ct := newCutTable(t)
	players := []*person{ct.ana, ct.caio}
	watchers := map[*person]*streamWatcher{}
	before := map[*person]*playv1.ListCombatLogResponse{}
	for _, p := range players {
		watchers[p] = ct.watchStream(p)
		before[p] = ct.logOf(p)
	}
	ct.needle(t, "cut-pending-master-line", cutPendingNeedle, ct.readsOfLog(ct.master))

	ct.toTurn(labelToren)

	done := ct.readsOfLog(ct.master)
	if contains(logReplyOf(done).body, cutPendingNeedle) {
		t.Errorf("the master still reads that the roll is awaited: %s", logReplyOf(done).body)
	}
	ct.needle(t, "cut-never-rolled-master-line", endedCut, done)
	after := map[*person][]reply{}
	for _, p := range players {
		after[p] = ct.readsOfLog(p)
		if now := ct.logOf(p); !proto.Equal(now, before[p]) {
			t.Errorf("%s reads %v after the drop, want the %v of before", p.name, now, before[p])
		}
		since := p.call(playv1connect.CombatServiceListCombatLogProcedure, &playv1.ListCombatLogRequest{CampaignId: ct.campaign, EncounterId: ct.encounter.GetId(), SinceSeq: before[p].GetLastSeq()})
		delta, ok := since.msg.(*playv1.ListCombatLogResponse)
		if !ok || delta.GetFull() || len(delta.GetRounds()) != 0 || delta.GetLastSeq() != before[p].GetLastSeq() {
			t.Errorf("%s's delta after the drop = %v, want nothing new and last_seq %d", p.name, delta, before[p].GetLastSeq())
		}
		for _, f := range ct.inspect(p, since, nil) {
			t.Errorf("the delta of %s: %s", p.name, f)
		}
	}
	ct.checkNothingOf(t, "after the drop", after)
	ct.checkStreamsOf(t, watchers)
}

// checkStreamsOf ends the combat and the session and looks in every event the players heard.
func (ct *cutTable) checkStreamsOf(t *testing.T, watchers map[*person]*streamWatcher) {
	t.Helper()
	m := ct.master
	must(m.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: ct.campaign, EncounterId: ct.encounter.GetId(), IdempotencyKey: newKey()})))
	must(m.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: ct.campaign, GameSessionId: ct.session})))
	for p, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", p.name)
		}
		for _, ev := range sw.events {
			body, err := protojson.Marshal(ev)
			if err != nil {
				t.Fatalf("marshal an event: %v", err)
			}
			for _, f := range ct.inspect(p, reply{status: 200, body: body, msg: ev}, nil) {
				t.Errorf("%s: event %s: %s", p.name, eventCase(ev), f)
			}
		}
	}
}
