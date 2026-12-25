package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The live streams after the master's list of who stands beside whom (RN-10, RN-25): the master hears of every
// mark; a player hears of one that changes a pair of their own combatant with a creature they see, and only that
// the combat changed; the table screen's stream carries no content.
func TestTheStreamsAfterTheMastersListOfWhoStandsBesideWhom(t *testing.T) {
	w := newWorld(t)
	sheet := &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30}
	seen, seenName := w.npc("stream-seen", sheet)
	unseen, unseenName := w.npc("stream-unseen", sheet)
	e, ids := w.theatreFight(t, w.pens, seen, unseen)
	pens, toren := ids[w.pens.GetId()], ids[w.toren.GetId()]
	npc, hidden := ids[seen.GetId()], ids[unseen.GetId()]
	w.hide(npc, false)
	w.hide(hidden, true)
	needles := []string{pens, toren, npc, hidden, seen.GetId(), unseen.GetId(), seenName, unseenName}

	watchers := map[*person]*streamWatcher{w.master: w.watchStream(w.master), w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}
	tv := w.watchTV(w.master)
	all := []*streamWatcher{watchers[w.master], watchers[w.ana], watchers[w.caio]}
	changed := &playv1.WatchGameSessionResponse_EncounterChanged{EncounterId: e.GetId(), Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE}

	// Each mark is made on the state the one before it left.
	for _, mark := range []besideMark{
		{"a pair of Ana's", npc, []string{pens}, []*person{w.ana}, []*person{w.caio}},
		{"a pair of Caio's", npc, []string{pens, toren}, []*person{w.caio}, []*person{w.ana}},
		{"one that names a hidden creature", pens, []string{npc, hidden}, nil, []*person{w.ana, w.caio}},
		{"one on a hidden creature", hidden, []string{pens, toren}, nil, []*person{w.ana, w.caio}},
	} {
		w.markAndListen(t, mark, watchers, all, changed)
	}
	requireContentless(t, tv, needles)
}

// besideMark is one mark of the master's, with who hears of it and who does not.
type besideMark struct {
	name   string
	on     string
	list   []string
	hears  []*person
	silent []*person
}

// markAndListen makes the mark and checks what each stream sent after it.
func (w *world) markAndListen(t *testing.T, mark besideMark, watchers map[*person]*streamWatcher, all []*streamWatcher, changed *playv1.WatchGameSessionResponse_EncounterChanged) {
	t.Helper()
	from := map[*person]int{}
	w.settle(all...)
	for p, sw := range watchers {
		from[p] = sw.count()
	}
	w.markBeside(mark.on, mark.list...)
	w.settle(all...)
	// The master hears of the combat too, with its revision, which is his to read.
	if !slices.ContainsFunc(watchers[w.master].since(from[w.master]), func(ev *playv1.WatchGameSessionResponse) bool {
		return ev.GetEncounterChanged().GetEncounterId() == changed.GetEncounterId()
	}) {
		t.Errorf("%s: the master heard nothing of the combat", mark.name)
	}
	for _, p := range mark.hears {
		requireOneChange(t, mark.name, p, watchers[p], from[p], changed)
	}
	for _, p := range mark.silent {
		if events := eventsAfter(watchers[p], from[p]); len(events) != 0 {
			t.Errorf("%s: %s heard %v, want nothing", mark.name, p.name, events)
		}
	}
}

// requireOneChange checks that the person's stream sent, after from, the one change and nothing else.
func requireOneChange(t *testing.T, mark string, p *person, sw *streamWatcher, from int, changed *playv1.WatchGameSessionResponse_EncounterChanged) {
	t.Helper()
	var got []*playv1.WatchGameSessionResponse_EncounterChanged
	for _, ev := range sw.since(from) {
		if c := ev.GetEncounterChanged(); c != nil {
			got = append(got, c)
		}
	}
	if len(got) != 1 || !proto.Equal(got[0], changed) {
		t.Errorf("%s: %s heard %v, want one encounter_changed with the combat and its mode alone", mark, p.name, got)
	}
	if events := eventsAfter(sw, from); len(events) != 1 {
		t.Errorf("%s: %s heard %v, want the one event", mark, p.name, events)
	}
}

// requireContentless checks that the table screen's stream carried no content.
func requireContentless(t *testing.T, tv *tvWatcher, needles []string) {
	t.Helper()
	tv.mu.Lock()
	events := slices.Clone(tv.events)
	tv.mu.Unlock()
	for _, ev := range events {
		if kind := tvEventCase(ev); kind != "ready" && kind != "heartbeat" && kind != "changed" {
			t.Errorf("the table screen's stream sent %q: %v", kind, ev)
		}
		requireClean(t, "the table screen", "its stream", jsonOf(ev), append(slices.Clone(needles), "beside"))
	}
}
