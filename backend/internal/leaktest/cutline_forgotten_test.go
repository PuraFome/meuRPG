package leaktest

import (
	"reflect"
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
		delta := must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: ct.campaign, EncounterId: ct.encounter.GetId(), SinceSeq: before[p].GetLastSeq()})))
		if delta.GetFull() || len(delta.GetRounds()) != 0 || delta.GetLastSeq() != before[p].GetLastSeq() {
			t.Errorf("%s's delta after the drop = %v, want nothing new and last_seq %d", p.name, delta, before[p].GetLastSeq())
		}
		for _, f := range ct.inspect(p, since, nil) {
			t.Errorf("the delta of %s: %s", p.name, f)
		}
	}
	ct.checkNothingOf(t, "after the drop", after)
	ct.checkStreamsOf(t, watchers)
}

// The drop moves no revision (it takes a session seq, as every secret event does): the end of the turn that drops the question
// moves each player's revision, and the revisions of the hints they hear, exactly as much as the same end of turn at a table where
// no question waits.
func TestTheDropOfACutQuestionMovesNoPlayersRevision(t *testing.T) {
	for name, fog := range map[string]bool{"a map with the fog of war": true, "a map without it": false} {
		t.Run(name, func(t *testing.T) {
			asked := newCutSetup(t, false, fog)
			asked.attackAndCut(t, false)
			got := asked.numbersOfTheTurnsEnd(t)
			control := newCutSetup(t, false, fog)
			want := control.numbersOfTheTurnsEnd(t)
			if n := asked.drops(t); n != 1 {
				t.Errorf("the table with the question wrote %d held_roll_dropped event(s), want one", n)
			}
			if n := control.drops(t); n != 0 {
				t.Errorf("the table without a question wrote %d held_roll_dropped event(s), want none", n)
			}
			for who, n := range want {
				if !reflect.DeepEqual(got[who], n) {
					t.Errorf("%s: the numbers moved by %+v with a question waiting, want the %+v of the end of turn without one", who, got[who], n)
				}
			}
		})
	}
}

// drops counts the events that ended the wait of a held roll in the table's session.
func (ct *cutTable) drops(t *testing.T) int {
	t.Helper()
	var n int
	err := ct.pool.QueryRow(t.Context(), `SELECT count(*) FROM session_events WHERE game_session_id = $1 AND kind = 'held_roll_dropped'`, ct.session).Scan(&n)
	if err != nil {
		t.Fatalf("count the drops: %v", err)
	}
	return n
}

// turnNumbers is how far one player's numbers went: the revision they read, and the revision of each EncounterChanged they heard,
// counted from the one read before (0 stays 0: the hint of a fog map says "read it again").
type turnNumbers struct {
	revision int32
	hints    []int32
}

func (ct *cutTable) numbersOfTheTurnsEnd(t *testing.T) map[string]turnNumbers {
	t.Helper()
	players := []*person{ct.ana, ct.caio}
	watchers := make([]*streamWatcher, len(players))
	for i, p := range players {
		watchers[i] = ct.watchStream(p)
	}
	ct.settle(watchers...)
	before, heard := make([]int32, len(players)), make([]int, len(players))
	for i, p := range players {
		before[i], heard[i] = ct.encounterOf(p).GetRevision(), watchers[i].count()
	}

	ct.toTurn(labelToren)

	ct.settle(watchers...)
	out := map[string]turnNumbers{}
	for i, p := range players {
		m := turnNumbers{revision: ct.encounterOf(p).GetRevision() - before[i]}
		for _, ev := range watchers[i].since(heard[i]) {
			if hint := ev.GetEncounterChanged(); hint != nil {
				n := hint.GetRevision()
				if n != 0 {
					n -= before[i]
				}
				m.hints = append(m.hints, n)
			}
		}
		out[p.name] = m
	}
	return out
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
