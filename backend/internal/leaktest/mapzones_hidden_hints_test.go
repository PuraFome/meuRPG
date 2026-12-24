package leaktest

import (
	"slices"
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The hint of a hidden caster's area (RN-10): the area's move, the edit of who is in it, their undo and its end by the
// master reach the master's stream alone. Each case runs a table where the master makes the calls and one where they make
// none, and compares the hints each player heard as a list: the two must be the same. The table screen is the master's
// tab and hears the master's hints, so what is checked of it is its stage.

var moonCaster = &hiddenCaster{level: 5, spells: []string{"spell:moonbeam"}}

// hintCases are the hints of one stream, one name each, without the heartbeats.
func hintCases(events []*playv1.WatchGameSessionResponse) []string {
	var out []string
	for _, ev := range events {
		if ev.GetHeartbeat() != nil {
			continue
		}
		r := ev.ProtoReflect()
		if fd := r.WhichOneof(r.Descriptor().Oneofs().ByName("event")); fd != nil {
			out = append(out, string(fd.Name()))
		}
	}
	return out
}

// wantOnlyTheMasterHearsMore checks the players heard the same in both runs, and the master more when the calls ran.
func wantOnlyTheMasterHearsMore(t *testing.T, quiet, acted map[string][]string) {
	t.Helper()
	for who, want := range quiet {
		got := acted[who]
		if who == "master" {
			if len(got) <= len(want) {
				t.Errorf("the master heard %v with the calls and %v without, so the test proves nothing", got, want)
			}
			continue
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s heard %v, want %v: what a table with no such call hears", who, got, want)
		}
	}
}

func (w *world) undoLast(encounterID string) {
	log := must(w.master.combat.ListCombatLog(w.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounterID})))
	must(w.master.combat.UndoLastAction(w.t.Context(), rq(&playv1.UndoLastActionRequest{
		CampaignId: w.campaign, EncounterId: encounterID, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
}

func (w *world) endArea(encounterID, zoneID string) {
	must(w.master.combat.EndSpellZone(w.t.Context(), rq(&playv1.EndSpellZoneRequest{
		CampaignId: w.campaign, EncounterId: encounterID, ZoneId: zoneID, IdempotencyKey: newKey(),
	})))
}

func TestTheHintOfAHiddenCastersAreaOnAMapReachesNoPlayer(t *testing.T) {
	run := func(calls bool) map[string][]string {
		z := newZoneTableOf(t, moonCaster)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%v", r)
			}
		}()
		z.untilTurn(z.casterC)
		zones := z.cast(z.master, z.casterC, "spell:moonbeam", 2, awayCol, awayRow).GetEncounter().GetZones()
		if len(zones) != 1 {
			t.Fatalf("the master's cast holds the zones %v, want the beam", zones)
		}
		zoneID := zones[0].GetId()
		watchers := z.streamsOf()
		if calls {
			must(z.master.combat.MoveSpellZone(t.Context(), rq(&playv1.MoveSpellZoneRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: zoneID, Origin: &playv1.SpellOrigin{Col: awayCol, Row: awayRow - 2}, IdempotencyKey: newKey(),
			})))
			z.undoLast(z.enc.GetId())
			z.endArea(z.enc.GetId(), zoneID)
			requireClean(t, "the table screen", "its stage", z.screenRead(), []string{zoneID, z.casterC})
		}
		events := z.endAndCollect(watchers)
		return map[string][]string{"master": hintCases(events[z.master]), "ana": hintCases(events[z.ana]), "caio": hintCases(events[z.caio])}
	}
	wantOnlyTheMasterHearsMore(t, run(false), run(true))
}

// untilHiddenCaster passes the turns until the hidden druid's.
func (z *theatreTable) untilHiddenCaster() {
	for range 20 {
		if z.current().GetCurrentCombatantId() == z.casterC {
			return
		}
		z.endTurn()
	}
	z.t.Fatal("the turn never came to the hidden druid")
}

// hintsOf waits for the streams to end with the session and gives each person's hints.
func (z *theatreTable) hintsOf(watchers map[*person]*streamWatcher) map[string][]string {
	names := map[*person]string{z.master: "master", z.ana: "ana", z.caio: "caio"}
	out := map[string][]string{}
	for p, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			z.t.Fatalf("%s's stream did not end with the session", p.name)
		}
		out[names[p]] = hintCases(sw.since(0))
	}
	return out
}

func TestTheHintOfAHiddenCastersAreaWithoutAMapReachesNoPlayer(t *testing.T) {
	run := func(calls bool) map[string][]string {
		z := newTheatreTableOf(t, true)
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("%v", r)
			}
		}()
		z.untilHiddenCaster()
		zones := must(z.master.combat.CastSpell(t.Context(), rq(&playv1.CastSpellRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), CasterId: z.casterC, SpellKey: "spell:moonbeam", Slot: &playv1.SpellSlot{Level: 2}, IdempotencyKey: newKey(),
		}))).GetEncounter().GetZones()
		if len(zones) != 1 {
			t.Fatalf("the cast leaves the zones %v, want the beam", zones)
		}
		zoneID := zones[0].GetId()
		z.endTurn()
		z.untilHiddenCaster() // the next turn, with the action free
		watchers := z.streams()
		if calls {
			z.edit(zoneID, nil, []string{z.lurkC})
			z.undoLast(z.enc.GetId())
			must(z.master.combat.MoveSpellZone(t.Context(), rq(&playv1.MoveSpellZoneRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), ZoneId: zoneID, ByCaster: true, CombatantIds: []string{z.lurkC}, IdempotencyKey: newKey(),
			})))
			z.undoLast(z.enc.GetId())
			z.endArea(z.enc.GetId(), zoneID)
			screen := must(z.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))
			requireClean(t, "the table screen", "its stage", jsonOf(screen), []string{zoneID, z.casterC})
		}
		must(z.master.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey()})))
		must(z.master.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: z.campaign, GameSessionId: z.session})))
		return z.hintsOf(watchers)
	}
	wantOnlyTheMasterHearsMore(t, run(false), run(true))
}
