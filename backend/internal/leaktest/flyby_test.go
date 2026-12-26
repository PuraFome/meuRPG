package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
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

// flybyMount is a fight where Caio's paladin, on turn, rides a flying NPC of the master's in the air, beside two foes of the
// mount: a table creature made from the giant eagle with one trait of the name given. It answers the move options of the
// mount as Caio and as the master read them.
func flybyMount(t *testing.T, trait string) (caio, master *playv1.GetMoveOptionsResponse) {
	t.Helper()
	rt := newRollsTableFog(t, false, nil)
	w, m := rt.world, rt.master
	ctx := t.Context()
	e := rt.encounterOf(m)
	entry := must(m.table.CreateTableEntry(ctx, rq(&rulesv1.CreateTableEntryRequest{
		CampaignId: w.campaign, Body: &rulesv1.CreateTableEntryRequest_TableCreature{TableCreature: &rulesv1.TableCreature{
			NamePt: "Montaria", BaseKey: "monster:giant-eagle", Traits: []*rulesv1.TableCreatureTrait{{NamePt: trait, TextPt: "x"}},
		}},
	}))).GetEntry()
	mount := must(m.combat.AddMonsters(ctx, rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey(), CreatureKey: entry.GetKey(), Count: 1, Name: "Montaria", Hidden: new(false),
	}))).GetCombatantIds()[0]
	rider := rt.ids[labelToren]
	must(m.combat.SetCombatantSide(ctx, rq(&playv1.SetCombatantSideRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: mount, IdempotencyKey: newKey(), Side: playv1.CombatantSide_COMBATANT_SIDE_PARTY})))
	w.placeForced(m, e.GetId(), placement{mount, 5, 5})
	must(m.combat.SetCombatantMount(ctx, rq(&playv1.SetCombatantMountRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: mount, IdempotencyKey: newKey(), Kind: "controlled"})))
	w.placeForced(m, e.GetId(), placement{rider, 5, 4})
	must(m.combat.MountCombatant(ctx, rq(&playv1.MountCombatantRequest{CampaignId: w.campaign, EncounterId: e.GetId(), RiderId: rider, MountId: mount, IdempotencyKey: newKey()})))
	if _, err := w.pool.Exec(ctx, `UPDATE combatants SET airborne = true WHERE id = $1`, mount); err != nil {
		t.Fatalf("put the mount in the air: %v", err)
	}
	rt.endTurn(rt.master) // the turn was running before the pair was made: the next one of the rider is theirs
	rt.toTurn(labelToren)
	read := func(p *person) *playv1.GetMoveOptionsResponse {
		return must(p.combat.GetMoveOptions(ctx, rq(&playv1.GetMoveOptionsRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: mount, Mode: playv1.MoveMode_MOVE_MODE_FLY})))
	}
	return read(rt.caio), read(m)
}

// marked says whether a square of the answer warns of an opportunity attack.
func marked(res *playv1.GetMoveOptionsResponse) bool {
	return slices.ContainsFunc(res.GetReachable(), func(r *playv1.ReachableSquare) bool { return len(r.GetProvokesReactorIds()) > 0 })
}

// A player's warning for a mount that is not theirs says nothing of the mount's traits: a rider reads the same move options on
// two mounts that differ only in Flyby. The master's warning for the one with the trait marks no square.
func TestRN21_AFlybyOfAnothersCreatureReadsAsNone(t *testing.T) {
	t.Parallel()
	flies, masterFlies := flybyMount(t, "Flyby")
	plain, masterPlain := flybyMount(t, "Penas")
	if got, want := readText(t, flies), readText(t, plain); got != want {
		t.Errorf("Caio reads the Flyby of the mount:\n%s\n--- without the trait\n%s", got, want)
	}
	if !marked(plain) || !marked(masterPlain) {
		t.Fatal("the positive control failed: no square of the plain mount is marked")
	}
	if marked(masterFlies) {
		t.Error("the master's warning marks a square for a flier with Flyby")
	}
}
