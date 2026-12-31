package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The master ends the turn of a player's roll that waits for a question, which drops the roll, and takes the end back,
// which writes it again. No other player and not the table screen reads that there was such a roll, whose it was or its
// numbers, at either moment (RN-10). The roller's player reads it again (the positive control).
func TestTheDroppedRollOfAnEndedTurnAndItsUndoReachOnlyWhoMayReadThem(t *testing.T) {
	rt := newRollsTable(t)
	w, m, caio, ana := rt.world, rt.master, rt.caio, rt.ana
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	rt.toTurn(labelToren)
	rt.encounter = rt.encounterOf(m)
	rt.giveDie(labelToren)
	offer := rt.mustAttack(caio, labelToren, dagger, "Esqueleto", []int32{14}, nil).GetHeldRollOffer()
	if offer == nil {
		t.Fatal("Toren's attack is not held")
	}
	// Numbers and a text no other answer can hold, written in the waiting roll.
	text := w.secrets.marker("held-undo-text", caio)
	face, modifier, total := w.secrets.number("held-undo-face", 983), w.secrets.number("held-undo-modifier", 7322), w.secrets.number("held-undo-total", 7321)
	if _, err := rt.pool.Exec(t.Context(), `UPDATE inspiration_holds SET faces = ARRAY[$2::INT4], modifier = $3, total = $4, reroll_source = $5 WHERE id = $1`,
		offer.GetHoldId(), face, modifier, total, text); err != nil {
		t.Fatalf("mark the waiting roll: %v", err)
	}
	watch := heldWatch{
		rt: rt, needles: []string{w.secrets.id("held-undo-roll", offer.GetHoldId(), caio), text},
		numbers: []*canary{w.canaryOf("held-undo-face"), w.canaryOf("held-undo-modifier"), w.canaryOf("held-undo-total")},
	}
	watch.wantRollerReads(t, "before the end")
	w.tableScreenOfTheCombat(t)
	encounter := rt.encounter.GetId()
	listeners := map[*person]*streamWatcher{ana: w.watchStream(ana), caio: w.watchStream(caio)}

	// Pensantus shares the turn and still acts: the end of a part has a line in the log, the end of a whole turn has none.
	if _, err := rt.pool.Exec(t.Context(), `UPDATE combatants SET turn_state = 'acting' WHERE id = $1`, rt.ids[labelPens]); err != nil {
		t.Fatalf("share the turn: %v", err)
	}
	rt.endTurn(m)
	var kept int
	if err := rt.pool.QueryRow(t.Context(), `SELECT count(*) FROM session_events WHERE kind = 'turn_part_ended' AND payload->'turn' ? 'rolls'`).Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("ends that keep a dropped roll = %d (%v), want 1: the case is not the one under test", kept, err)
	}
	watch.readAll(t, "after the end")
	rt.wantPartEndRead(t, ana)
	log := must(m.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounter})))
	must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: encounter, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
	watch.wantRollerReads(t, "after the undo")
	watch.readAll(t, "after the undo")
	w.settle(listeners[ana], listeners[caio])
	watch.wantHeard(t, listeners[ana], listeners[caio])

	// What is built of the whole combat's events, once it is over.
	must(m.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: encounter, IdempotencyKey: newKey()})))
	watch.clean(t, "Ana", "in the highlights", ana.call(playv1connect.CombatServiceGetCombatHighlightsProcedure, &playv1.GetCombatHighlightsRequest{CampaignId: w.campaign, EncounterId: encounter}))
}

// wantPartEndRead wants a line of a part's end in what p reads: it is the one built of the event that keeps the roll.
func (rt *rollsTable) wantPartEndRead(t *testing.T, p *person) {
	t.Helper()
	log := must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId()})))
	for _, r := range log.GetRounds() {
		if slices.ContainsFunc(r.GetEntries(), func(l *playv1.CombatLogEntry) bool {
			return l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_TURN_PART_ENDED
		}) {
			return
		}
	}
	t.Fatal("the line of the part's end is not read: the rest proves nothing")
}

// heldWatch is what of a waiting roll only its readers may read.
type heldWatch struct {
	rt      *rollsTable
	needles []string // its id and a text of its row
	numbers []*canary
}

// wantRollerReads is the positive control: who rolled it reads its numbers where the question is listed.
func (h heldWatch) wantRollerReads(t *testing.T, when string) {
	t.Helper()
	r := h.rt.caio.call(playv1connect.ResourceServiceListHeldRollsProcedure, &playv1.ListHeldRollsRequest{CampaignId: h.rt.campaign})
	for _, c := range h.numbers {
		if !holdsNumber(r, c) {
			t.Fatalf("%s: Caio does not read %s in his questions: the rest proves nothing: %s", when, c, r.body)
		}
	}
}

func (h heldWatch) clean(t *testing.T, who, when string, r reply) {
	t.Helper()
	if !r.ok() {
		t.Fatalf("%s, %s: %d %s", who, when, r.status, r.body)
	}
	requireClean(t, who, when, string(r.body), h.needles)
	for _, c := range h.numbers {
		if holdsNumber(r, c) {
			t.Errorf("%s reads %s %s: %s", who, c, when, r.body)
		}
	}
}

// readAll reads, as the other player and as the table screen, what is built of the combat.
func (h heldWatch) readAll(t *testing.T, when string) {
	t.Helper()
	rt := h.rt
	encounter := rt.encounter.GetId()
	for procedure, req := range map[string]proto.Message{
		playv1connect.CombatServiceGetEncounterProcedure:    &playv1.GetEncounterRequest{CampaignId: rt.campaign},
		playv1connect.CombatServiceListCombatLogProcedure:   &playv1.ListCombatLogRequest{CampaignId: rt.campaign, EncounterId: encounter},
		playv1connect.CombatServiceGetTurnOptionsProcedure:  &playv1.GetTurnOptionsRequest{CampaignId: rt.campaign, EncounterId: encounter, CombatantId: rt.ids[labelPens]},
		playv1connect.PlayServiceListTrapActivityProcedure:  &playv1.ListTrapActivityRequest{CampaignId: rt.campaign},
		playv1connect.ResourceServiceListHeldRollsProcedure: &playv1.ListHeldRollsRequest{CampaignId: rt.campaign},
	} {
		h.clean(t, "Ana", when+" in "+procedure, rt.ana.call(procedure, req))
	}
	screen := must(rt.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: rt.campaign})))
	if screen.GetStage().GetCombat() == nil {
		t.Fatalf("%s: the table screen shows no combat", when)
	}
	h.clean(t, "the table screen", when, reply{status: 200, body: []byte(jsonOf(screen)), msg: screen})
	if got := rt.listHeld(rt.ana); len(got) != 0 {
		t.Errorf("%s: Ana lists %v, want no question", when, got)
	}
}

// wantHeard wants no hint of the held rolls in the other player's stream, nor anything of the roll in it.
func (h heldWatch) wantHeard(t *testing.T, ana, caio *streamWatcher) {
	t.Helper()
	for _, ev := range ana.since(0) {
		if eventCase(ev) == "held_rolls_changed" {
			t.Error("Ana is told that a question of a roll changed")
		}
		h.clean(t, "Ana", "in her stream", reply{status: 200, body: []byte(jsonOf(ev)), msg: ev})
	}
	if !slices.ContainsFunc(caio.since(0), func(ev *playv1.WatchGameSessionResponse) bool { return eventCase(ev) == "held_rolls_changed" }) {
		t.Error("Caio heard no hint of the held rolls (the positive control)")
	}
}
