package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// whatAPlayerReads is what each player gets of a creature's move from (9, 9) to (6, 9): the stream, the combat and the log,
// with the IDs and the times blanked. The creature starts beside Pensantus, or with him far from the whole path.
func whatAPlayerReads(t *testing.T, key string, beside bool) map[string]string {
	t.Helper()
	rt := newRollsTableFog(t, false, nil)
	w, m := rt.world, rt.master
	ctx := t.Context()
	e := rt.encounterOf(m)
	rt.ids["Coruja"] = must(m.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), CreatureKey: key, Count: 1, Name: "Coruja", Hidden: new(false),
	}))).GetCombatantIds()[0]
	pens := placement{rt.ids[labelPens], 10, 9}
	if !beside {
		pens.col, pens.row = 7, 2
	}
	w.placeForced(m, e.GetId(), placement{rt.ids["Coruja"], 9, 9}, pens)
	rt.toTurn("Coruja")

	players := map[string]*person{"Ana": rt.ana, "Caio": rt.caio}
	streams, from := map[string]*streamWatcher{}, map[string]int{}
	for name, p := range players {
		streams[name] = w.watchStream(p)
	}
	w.settle(streams["Ana"], streams["Caio"])
	for name, sw := range streams {
		from[name] = sw.count()
	}
	must(m.combat.MoveCombatant(ctx, rq(&playv1.MoveCombatantRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: rt.ids["Coruja"], IdempotencyKey: newKey(), Col: 6, Row: 9})))
	w.settle(streams["Ana"], streams["Caio"])
	out := map[string]string{}
	for name, p := range players {
		var heard []string
		for _, ev := range streams[name].since(from[name]) {
			if ev.GetHeartbeat() == nil {
				heard = append(heard, readText(t, ev))
			}
		}
		slices.Sort(heard)
		enc := rt.encounterOf(p)
		for _, c := range enc.GetCombatants() {
			if c.GetId() == rt.ids[labelPens] {
				c.Col, c.Row = 0, 0 // where he stands is the difference between the two tables
			}
		}
		log := must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e.GetId()})))
		out[name] = strings.Join(heard, "\n") + "\n" + readText(t, enc) + "\n" + readText(t, log)
	}
	return out
}

// A creature with Flyby that flies away from a player's character offers nothing, and nothing tells that player why: each
// reads what they read of the same flight out of anybody's reach.
func TestRN21_AFlybyReadsAsAMoveOutOfEveryReach(t *testing.T) {
	t.Parallel()
	near, far := whatAPlayerReads(t, "monster:owl", true), whatAPlayerReads(t, "monster:owl", false)
	for _, who := range []string{"Ana", "Caio"} {
		if near[who] != far[who] {
			t.Errorf("%s reads the Flyby:\n%s\n--- out of every reach\n%s", who, near[who], far[who])
		}
	}
	// The positive control: a flyer without the trait is an offer, which the reactor's player reads.
	if near, far := whatAPlayerReads(t, "monster:hawk", true), whatAPlayerReads(t, "monster:hawk", false); near["Ana"] == far["Ana"] {
		t.Error("Ana reads a flyer that provokes as one that does not: the comparison sees nothing")
	}
}

// readText is a message as text, with the IDs and the times blanked.
func readText(t *testing.T, msg proto.Message) string {
	t.Helper()
	b, err := protojson.Marshal(msg)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return strings.Join(strings.Fields(readTime.ReplaceAllString(readID.ReplaceAllString(string(b), "ID"), "TIME")), "")
}
