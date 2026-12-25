package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The age of a window (opened_at, open_ms) reaches the master and the player it asks, and nobody else: what everyone else reads
// is the same byte for byte whatever the age, and a hidden creature's window has none (RN-10, RN-31).
func TestTheAgeOfAWindowReachesOnlyWhoAnswersIt(t *testing.T) {
	t.Run("a window of Caio's", func(t *testing.T) {
		w, window := featureAskedOfCaio(t, false)
		before := w.haloBytes(w.master, w.caio, w.ana)
		w.ageWindow(t, window)
		after := w.haloBytes(w.master, w.caio, w.ana)
		requireNoAge(t, w.ana, after[w.ana])
		requireSame(t, w.ana, before[w.ana], after[w.ana])
		for _, p := range []*person{w.master, w.caio} { // the positive control
			if !contains(after[p], `"openedAt"`) || bytes.Equal(after[p], before[p]) {
				t.Errorf("%s, who answers, does not read the window's age", p.name)
			}
		}
	})
	t.Run("a hidden creature's window", func(t *testing.T) {
		w, window := featureAskedOfCaio(t, true)
		before := w.haloBytes(w.master, w.caio, w.ana)
		w.ageWindow(t, window)
		after := w.haloBytes(w.master, w.caio, w.ana)
		for _, p := range []*person{w.master, w.caio, w.ana} {
			requireNoAge(t, p, after[p])
		}
		requireSame(t, w.caio, before[w.caio], after[w.caio])
		requireSame(t, w.ana, before[w.ana], after[w.ana])
	})
}

// An opportunity offer has its age the same way (RN-10, RN-31).
func TestTheAgeOfAnOfferReachesOnlyWhoAnswersIt(t *testing.T) {
	rt := skeletonProvokes(t)
	before := rt.offerBytes(rt.master, rt.caio, rt.ana)
	if _, err := rt.pool.Exec(t.Context(), `UPDATE opportunity_offers SET created_at = created_at - INTERVAL '1 hour'`); err != nil {
		t.Fatal(err)
	}
	after := rt.offerBytes(rt.master, rt.caio, rt.ana)
	requireNoAge(t, rt.ana, after[rt.ana])
	requireSame(t, rt.ana, before[rt.ana], after[rt.ana])
	for _, p := range []*person{rt.master, rt.caio} { // the positive control
		if !contains(after[p], `"openedAt"`) || bytes.Equal(after[p], before[p]) {
			t.Errorf("%s, who answers, does not read the offer's age", p.name)
		}
	}
}

// featureAskedOfCaio is a fight with the window of Toren's feature open, for a goblin in view or hidden.
func featureAskedOfCaio(t *testing.T, hidden bool) (*world, string) {
	t.Helper()
	w := haloWorld(t)
	goblin := w.haloFightOf([]rulesv1.FeatureTriggerKind{rulesv1.FeatureTriggerKind_FEATURE_TRIGGER_KIND_ENEMY_STARTS_TURN_WITHIN}, [2]int32{5, 3}, hidden)
	w.passToGoblin(goblin)
	window := windowOfKind(w.master, w, playv1.ReactionKind_REACTION_KIND_FEATURE)
	if window == nil {
		t.Fatal("no window of the feature")
	}
	return w, window.GetId()
}

// haloBytes is what each of the readers reads of the combat, as bytes.
func (w *world) haloBytes(readers ...*person) map[*person][]byte {
	w.t.Helper()
	out := map[*person][]byte{}
	for _, p := range readers {
		for _, r := range w.haloReads(p) {
			out[p] = append(out[p], r.body...)
		}
	}
	return out
}

// offerBytes is what each of the readers reads of the combat of the offer, as bytes.
func (rt *rollsTable) offerBytes(readers ...*person) map[*person][]byte {
	rt.t.Helper()
	out := map[*person][]byte{}
	for _, p := range readers {
		out[p] = p.call(playv1connect.CombatServiceGetEncounterProcedure, &playv1.GetEncounterRequest{CampaignId: rt.campaign}).body
	}
	return out
}

// ageWindow makes the window an hour older.
func (w *world) ageWindow(t *testing.T, id string) {
	t.Helper()
	if _, err := w.pool.Exec(t.Context(), `UPDATE reaction_windows SET created_at = created_at - INTERVAL '1 hour' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func requireNoAge(t *testing.T, p *person, got []byte) {
	t.Helper()
	if contains(got, "openedAt") || contains(got, "openMs") {
		t.Errorf("%s reads an age of the window", p.name)
	}
}

func requireSame(t *testing.T, p *person, before, after []byte) {
	t.Helper()
	if !bytes.Equal(before, after) {
		t.Errorf("%s reads something else when the window is older", p.name)
	}
}
