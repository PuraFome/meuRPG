package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The age of a window (opened_at, open_ms) reaches the master and the player it asks, and nobody else: what everyone else reads
// is the same byte for byte whatever the age, and a hidden creature's window has none (RN-10, RN-31).
func TestTheAgeOfAWindowReachesOnlyWhoAnswersIt(t *testing.T) {
	for name, hidden := range map[string]bool{"a window of Caio's": false, "a hidden creature's window": true} {
		t.Run(name, func(t *testing.T) {
			w := haloWorld(t)
			goblin := w.haloFightOf([]rulesv1.FeatureTriggerKind{rulesv1.FeatureTriggerKind_FEATURE_TRIGGER_KIND_ENEMY_STARTS_TURN_WITHIN}, [2]int32{5, 3}, hidden)
			w.passToGoblin(goblin)
			window := windowOfKind(w.master, w, playv1.ReactionKind_REACTION_KIND_FEATURE)
			if window == nil {
				t.Fatal("no window of the feature")
			}
			others := []*person{w.ana}
			askers := []*person{w.master, w.caio}
			if hidden { // Caio is not asked: the question is the master's alone
				others, askers = []*person{w.ana, w.caio, w.master}, nil
			}
			bodies := func(p *person) (out []byte) {
				for _, r := range w.haloReads(p) {
					out = append(out, r.body...)
				}
				return out
			}
			before := map[*person][]byte{}
			for _, p := range append(askers, others...) {
				before[p] = bodies(p)
			}
			if _, err := w.pool.Exec(t.Context(), `UPDATE reaction_windows SET created_at = created_at - INTERVAL '1 hour' WHERE id = $1`, window.GetId()); err != nil {
				t.Fatal(err)
			}
			for _, p := range others {
				got := bodies(p)
				if hidden && p == w.master { // the master reads the window, whose "unanswered" does not follow its age either
					if contains(got, "openedAt") || contains(got, "openMs") {
						t.Errorf("%s reads an age of a hidden creature's window", p.name)
					}
					continue
				}
				if contains(got, "openedAt") || contains(got, "openMs") || !bytes.Equal(got, before[p]) {
					t.Errorf("%s reads something of the window's age", p.name)
				}
			}
			for _, p := range askers { // the positive control
				if got := bodies(p); !contains(got, `"openedAt"`) || bytes.Equal(got, before[p]) {
					t.Errorf("%s, who answers, does not read the window's age", p.name)
				}
			}
		})
	}
}
