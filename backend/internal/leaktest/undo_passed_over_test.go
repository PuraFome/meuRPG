package leaktest

import (
	"bytes"
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The master undoes the action before he hid a creature: the creature stays hidden from the players, and none of them
// is offered an undo (RN-10).
func TestAnUndoPastAHiddenCreatureShowsThePlayersNothingOfIt(t *testing.T) {
	w := newWorld(t)
	name := w.secrets.public("undo-hidden-name")
	hound := w.monsterOnTurn("monster:hell-hound", name, false)
	m, e := w.master, w.encounter.GetId()
	w.seenByAna(hound) // before the damage, which stays the last action
	must(m.combat.AdjustCombatantHitPoints(t.Context(), rq(&playv1.AdjustCombatantHitPointsRequest{
		CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(),
		Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1},
	})))
	board := &playv1.GetEncounterRequest{CampaignId: w.campaign}
	if r := w.ana.call(playv1connect.CombatServiceGetEncounterProcedure, board); !bytes.Contains(r.body, []byte(hound.GetId())) {
		t.Fatalf("Ana does not read the hound before it is hidden: the rest proves nothing")
	}
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Hidden: true})))
	list := &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e}
	log := must(m.combat.ListCombatLog(t.Context(), rq(list)))
	must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: e, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
	for _, p := range []*person{w.ana, w.caio} {
		r := p.call(playv1connect.CombatServiceGetEncounterProcedure, board)
		if !r.ok() || bytes.Contains(r.body, []byte(hound.GetId())) || bytes.Contains(r.body, []byte(name)) {
			t.Errorf("%s reads the hidden creature after the undo: %d %s", p.name, r.status, r.body)
		}
		lines := p.call(playv1connect.CombatServiceListCombatLogProcedure, list)
		if !lines.ok() || bytes.Contains(lines.body, []byte(hound.GetId())) || bytes.Contains(lines.body, []byte(name)) {
			t.Errorf("%s reads a line of the hidden creature after the undo: %d %s", p.name, lines.status, lines.body)
		}
		if got := must(p.combat.ListCombatLog(t.Context(), rq(list))).GetUndoableEventId(); got != "" {
			t.Errorf("%s: the log offers to undo %s", p.name, got)
		}
	}
	requireClean(t, "the table screen", "the screen after the undo", jsonOf(w.tableScreenOfTheCombat(t)), []string{hound.GetId(), name})
}

// tableScreenOfTheCombat pins the combat on the table screen and reads it.
func (w *world) tableScreenOfTheCombat(t *testing.T) *playv1.GetTableScreenResponse {
	t.Helper()
	req := &playv1.GetTableScreenRequest{CampaignId: w.campaign}
	read := func() *playv1.GetTableScreenResponse {
		return must(w.master.screen.GetTableScreen(t.Context(), rq(req)))
	}
	w.chooseScreen(t, read().GetChoiceRevision(), false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	screen := read()
	if screen.GetStage().GetCombat() == nil {
		t.Fatalf("the table screen shows %v, want the combat", screen.GetStage().GetKind())
	}
	return screen
}

// wantNoNewTableLine fails when the table screen reads a line it did not read before.
func wantNoNewTableLine(t *testing.T, was, is *playv1.GetTableScreenResponse) {
	t.Helper()
	for _, line := range is.GetStage().GetCombat().GetLog() {
		if !slices.Contains(was.GetStage().GetCombat().GetLog(), line) {
			t.Errorf("the table screen reads a new line after the undo: %q", line)
		}
	}
}

// The master undoes a creature's act after he hid or showed it: the streams, the log, the encounter and the options
// tell no player anything of the creature they had not read before (RN-10).
func TestAnUndoPastAChangeOfWhoIsHiddenTellsThePlayersNothingNewOfTheCreature(t *testing.T) {
	for name, actedHidden := range map[string]bool{"acts in sight, then hidden": false, "acts hidden, then shown": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			hidden := w.secrets.public("undo-act-name")
			if actedHidden {
				hidden = w.secrets.marker("undo-act-name")
			}
			hound := w.monsterOnTurn("monster:hell-hound", hidden, actedHidden)
			w.seenByAna(hound)
			m, e := w.master, w.encounter.GetId()
			must(m.combat.RollAttack(t.Context(), rq(&playv1.RollAttackRequest{
				CampaignId: w.campaign, EncounterId: e, AttackerId: hound.GetId(), AttackKey: w.firstAttack(hound), TargetId: w.combatant(w.toren).GetId(),
				IdempotencyKey: newKey(), Roll: &playv1.RollAttackRequest_D20Face{D20Face: 2},
			})))
			must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Hidden: !actedHidden})))
			before := map[*person]playerView{w.ana: w.viewOf(w.ana, hound), w.caio: w.viewOf(w.caio, hound)}
			table := w.tableScreenOfTheCombat(t)
			listeners := map[*person]*streamWatcher{w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}
			log := must(m.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e})))
			must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: e, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
			w.settle(listeners[w.ana], listeners[w.caio])
			for p, was := range before {
				w.wantNothingNewOfTheAct(p, was, w.viewOf(p, hound), listeners[p], hound.GetId(), hidden)
			}
			after := w.tableScreenOfTheCombat(t)
			wantNoNewTableLine(t, table, after)
			if !actedHidden { // it ends hidden
				requireClean(t, "the table screen", "the screen after the undo", jsonOf(after), []string{hound.GetId(), hidden})
			}
		})
	}
}

// playerView is what a player reads of a creature and of the combat's lines.
type playerView struct {
	creature *playv1.Combatant
	options  []byte
	lines    []string
}

func (w *world) viewOf(p *person, creature *playv1.Combatant) (v playerView) {
	w.t.Helper()
	enc := must(p.combat.GetEncounter(w.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
	for _, c := range enc.GetCombatants() {
		if c.GetId() == creature.GetId() {
			v.creature = c
		}
		if p == w.ana && c.GetLabel() == w.combatant(w.pens).GetLabel() {
			v.options = p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, &playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: enc.GetId(), CombatantId: c.GetId()}).body
		}
	}
	for _, entry := range w.logOfPerson(p) {
		v.lines = append(v.lines, entry.GetId())
	}
	return v
}

// wantNothingNewOfTheAct requires that the creature reads as it did, that no line appeared, and that neither the options nor
// the stream name a creature the player does not read.
func (w *world) wantNothingNewOfTheAct(p *person, was, is playerView, stream *streamWatcher, creature, name string) {
	w.t.Helper()
	if !proto.Equal(was.creature, is.creature) {
		w.t.Errorf("%s reads the creature as %v after the undo, before %v", p.name, is.creature, was.creature)
	}
	for _, id := range is.lines {
		if !slices.Contains(was.lines, id) {
			w.t.Errorf("%s reads a new line %s after the undo", p.name, id)
		}
	}
	told := [][]byte{}
	for _, ev := range stream.since(0) {
		b, err := protojson.Marshal(ev)
		if err != nil {
			w.t.Fatal(err)
		}
		told = append(told, b)
	}
	if is.creature == nil {
		told = append(told, is.options)
	}
	for _, b := range told {
		if bytes.Contains(b, []byte(name)) || is.creature == nil && bytes.Contains(b, []byte(creature)) {
			w.t.Errorf("%s is told of the creature after the undo: %s", p.name, b)
		}
	}
}

// The master undoes the walk of a creature that was hidden when it walked and is shown now: a player reads it on the square
// it walked from, and no line that says it was there before or that a walk went back (RN-10).
func TestTheUndoOfAHiddenWalkTellsThePlayersOnlyWhereTheCreatureStands(t *testing.T) {
	w := newWorld(t)
	w.withoutFog()
	hound := w.monsterOnTurn("monster:hell-hound", w.secrets.public("undo-walk-name"), true)
	m, e := w.master, w.encounter.GetId()
	at := func(p *person) *playv1.Combatant {
		enc := must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
		for _, c := range enc.GetCombatants() {
			if c.GetId() == hound.GetId() {
				return c
			}
		}
		return nil
	}
	from := at(m)
	must(m.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Col: from.GetCol(), Row: from.GetRow() - 1,
	})))
	must(m.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e, CombatantId: hound.GetId(), IdempotencyKey: newKey(), Hidden: false})))
	before := map[*person][]*playv1.CombatLogEntry{w.ana: w.logOfPerson(w.ana), w.caio: w.logOfPerson(w.caio)}
	table := w.tableScreenOfTheCombat(t)
	log := must(m.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: e})))
	must(m.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{CampaignId: w.campaign, EncounterId: e, ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey()})))
	for p, was := range before {
		if got := at(p); got.GetCol() != from.GetCol() || got.GetRow() != from.GetRow() {
			t.Errorf("%s reads the creature at %d,%d after the undo, want %d,%d", p.name, got.GetCol(), got.GetRow(), from.GetCol(), from.GetRow())
		}
		if got := w.logOfPerson(p); !slices.EqualFunc(got, was, func(a, b *playv1.CombatLogEntry) bool { return proto.Equal(a, b) }) {
			t.Errorf("%s reads the lines %v after the undo, before %v", p.name, got, was)
		}
	}
	wantNoNewTableLine(t, table, w.tableScreenOfTheCombat(t))
}

// The walk of a hidden creature into an area, the save the server rolls for it and the undo of the walk tell no player
// anything (RN-10).
func TestTheUndoOfAHiddenCreaturesWalkIntoAnAreaTellsThePlayersNothing(t *testing.T) {
	z := newZoneTable(t, true)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	ctx := t.Context()
	z.untilTurn(z.wizardC)
	z.cast(z.ana, z.wizardC, "spell:moonbeam", 2, foeCol+3, foeRow)
	players := []*person{z.ana, z.caio}
	needles := []string{z.casterName, z.caster.GetId(), z.casterC}
	before := map[*person]zoneSeen{}
	for _, p := range players {
		before[p] = z.seenBy(p)
	}
	watchers := z.streamsOf()
	z.forceMove(z.casterC, foeCol+3, foeRow)
	list := &playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}
	log := must(z.master.combat.ListCombatLog(ctx, rq(list)))
	requireHolds(t, "master", "the log after the walk", jsonOf(log), []string{z.casterC})
	for _, p := range players {
		requireClean(t, p.name, "the combat and log after the walk", jsonOf(z.seenBy(p).log)+jsonOf(z.seenBy(p).e), needles)
		z.wantSeenAs(p, before[p])
	}
	must(z.master.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
	for _, p := range players {
		z.wantSeenAs(p, before[p])
	}
	requireClean(t, "the table screen", "the screen after the undo", jsonOf(z.tableScreenOfTheCombat(t)), needles)
	events := z.endAndCollect(watchers)
	for _, p := range players {
		requireClean(t, p.name, "the stream of the walk and its undo", bytesOf(events[p]), needles)
	}
}
