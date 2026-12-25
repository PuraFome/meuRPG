package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// hintsOfTheEnd ends a fight on a fog map and returns the encounter_changed each listener got, byte for byte but for the
// combat's ID, and the number the master's carries. With busy the master first changes what he keeps hidden there.
func hintsOfTheEnd(t *testing.T, busy bool) (players map[string][][]byte, master int32) {
	t.Helper()
	rt := newRollsTable(t)
	w, m := rt.world, rt.master
	ctx := t.Context()
	e := rt.encounterOf(m)
	if busy {
		w.placeForced(m, e.GetId(), placement{rt.ids["EscondidoA"], 14, 3}, placement{rt.ids["EscondidoA"], 15, 3}, placement{rt.ids["EscondidoB"], 16, 4})
	}
	listeners := map[string]*streamWatcher{"Ana": w.watchStream(rt.ana), "Caio": w.watchStream(rt.caio), "master": w.watchStream(m)}
	settle := func() { w.settle(listeners["Ana"], listeners["Caio"], listeners["master"]) }
	settle()
	from := map[string]int{}
	for name, sw := range listeners {
		from[name] = sw.count()
	}
	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	settle()
	players = map[string][][]byte{}
	for name, sw := range listeners {
		for _, ev := range sw.since(from[name]) {
			hint := ev.GetEncounterChanged()
			switch {
			case hint == nil:
			case name == "master":
				master = max(master, hint.GetRevision())
			default:
				blank := proto.CloneOf(hint)
				blank.EncounterId = ""
				b, err := proto.MarshalOptions{Deterministic: true}.Marshal(blank)
				if err != nil {
					t.Fatalf("marshal: %v", err)
				}
				players[name] = append(players[name], b)
			}
		}
	}
	return players, master
}

// The end of a fight tells a player the same bytes whatever the master hides on the map: no number to count by.
func TestRN10_TheHintOfTheEndOfAFightCarriesNothingOfWhatIsHidden(t *testing.T) {
	t.Parallel()
	quiet, quietRevision := hintsOfTheEnd(t, false)
	busy, busyRevision := hintsOfTheEnd(t, true)
	if quietRevision == 0 || busyRevision <= quietRevision {
		t.Fatalf("the master reads the revisions %d and %d: the hidden changes moved nothing", quietRevision, busyRevision)
	}
	for _, who := range []string{"Ana", "Caio"} {
		if len(quiet[who]) == 0 || !slices.EqualFunc(quiet[who], busy[who], slices.Equal) {
			t.Errorf("%s hears %v of a quiet fight and %v of one with hidden changes", who, quiet[who], busy[who])
		}
	}
}
