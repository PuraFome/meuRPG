package leaktest

import (
	"maps"
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master answers an effect's saving throw that the players may not read, and takes the answer back. A player hears of the
// undo no more than of the answer, and reads the combat and its log as before both (RN-10).
func TestTheUndoOfAHiddenEffectSaveTellsNoMoreThanItsAnswer(t *testing.T) {
	rt := newRollsTable(t)
	w, m, ana, caio := rt.world, rt.master, rt.ana, rt.caio
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn("EscondidoA")
	rt.encounter = rt.encounterOf(m)
	encounter := rt.encounter.GetId()
	must(m.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: encounter, IdempotencyKey: newKey(), CatalogKey: "spell:hold-person", TargetIds: []string{rt.ids["EscondidoA"]},
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10},
	})))
	rt.endTurn(m)
	i := slices.IndexFunc(rt.encounterOf(m).GetReactionWindows(), func(rw *playv1.ReactionWindow) bool {
		return rw.GetKind() == playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE
	})
	if i < 0 {
		t.Fatal("no save waits for the hidden creature: the case is not the one under test")
	}
	window := rt.encounterOf(m).GetReactionWindows()[i].GetId()

	// The revision a player reads counts what they could see, and never goes down: it is compared apart.
	revision := func(p *person) int32 { return rt.encounterOf(p).GetRevision() }
	reads := func(p *person) string {
		e := rt.encounterOf(p)
		e.Revision = 0
		return normalizeRead(jsonOf(e)) + normalizeRead(jsonOf(rt.logOf(p)))
	}
	before := map[*person]string{ana: reads(ana), caio: reads(caio)}
	players := []*person{ana, caio}
	listeners := map[*person]*streamWatcher{ana: w.watchStream(ana), caio: w.watchStream(caio), m: w.watchStream(m)}
	start := w.marks(listeners)
	must(m.lasting.RollEffectSave(t.Context(), rq(&playv1.RollEffectSaveRequest{
		CampaignId: w.campaign, EncounterId: encounter, WindowId: window, IdempotencyKey: newKey(), Roll: &playv1.RollEffectSaveRequest_D20Face{D20Face: 20},
	})))
	w.marks(listeners)
	answered := map[*person][]string{ana: kindsSince(listeners[ana], start[ana]), caio: kindsSince(listeners[caio], start[caio])}
	counted := map[*person]int32{ana: revision(ana), caio: revision(caio)}
	undoable := rt.logOf(m).GetUndoableEventId()
	undo := w.marks(listeners)
	must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: encounter, ExpectedEventId: undoable, IdempotencyKey: newKey()})))
	w.marks(listeners)

	if len(kindsSince(listeners[m], undo[m])) == 0 {
		t.Error("the master heard nothing of the undo (the positive control)")
	}
	for _, p := range players {
		for _, kind := range kindsSince(listeners[p], undo[p]) {
			if !slices.Contains(answered[p], kind) {
				t.Errorf("%s heard %s of the undo, and nothing of the kind of the answer (%v)", p.name, kind, answered[p])
			}
		}
		if got := revision(p); got != counted[p] {
			t.Errorf("%s reads revision %d after the undo, want the answer's %d", p.name, got, counted[p])
		}
		if got := reads(p); got != before[p] {
			t.Errorf("%s reads the combat differently after the answer and its undo:\n%s\nwant\n%s", p.name, got, before[p])
		}
	}
}

// marks settles the streams and says how many events each has.
func (w *world) marks(listeners map[*person]*streamWatcher) map[*person]int {
	w.t.Helper()
	w.settle(slices.Collect(maps.Values(listeners))...)
	out := map[*person]int{}
	for p, sw := range listeners {
		out[p] = len(sw.since(0))
	}
	return out
}

// kindsSince are the kinds of the events a stream got from the mark on, without the clock's and the marker's.
func kindsSince(sw *streamWatcher, from int) (kinds []string) {
	for _, ev := range sw.since(from) {
		if c := eventCase(ev); c != "heartbeat" && c != "current_map_changed" {
			kinds = append(kinds, c)
		}
	}
	return kinds
}
