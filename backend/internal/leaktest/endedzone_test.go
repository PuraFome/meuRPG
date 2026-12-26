package leaktest

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A hidden NPC's cloud is ended by the master with its concentration and given back by the undo: after the undo a player
// reads the combat, the log and the map as before the end, and neither the end nor the undo names the area or the caster
// to them. While it is ended the player reads no area; the master reads it again after the undo, with the same id.
func TestAHiddenCastersEndedAreaAndItsUndoTellThePlayersNothing(t *testing.T) {
	z := newZoneTable(t, true)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	ctx := t.Context()
	z.untilTurn(z.casterC)
	zoneID := z.cast(z.master, z.casterC, "spell:fog-cloud", 1, foeCol, foeRow).GetEncounter().GetZones()[0].GetId()
	players := []*person{z.ana, z.caio}
	before := map[*person]zoneSeen{}
	for _, p := range players {
		before[p] = z.seenBy(p)
	}
	needles := []string{z.casterName, z.caster.GetId(), z.casterC, zoneID}
	watchers := z.streamsOf()

	must(z.master.combat.SetCombatantConditions(ctx, rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.casterC, EndConcentration: true, IdempotencyKey: newKey(),
	})))
	for _, p := range players {
		now := z.seenBy(p)
		requireClean(t, p.name, "the combat with the area ended", jsonOf(now.e), needles)
		if len(now.e.GetZones()) != 0 || slices.Equal(now.states, before[p].states) {
			t.Errorf("%s reads %d areas and the same squares with the cloud ended: the row proves nothing", p.name, len(now.e.GetZones()))
		}
	}
	log := must(z.master.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	must(z.master.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
	for _, p := range players {
		z.wantSeenAs(p, before[p])
	}
	if zs := z.zonesOf(z.master); len(zs) != 1 || zs[0].GetId() != zoneID {
		t.Errorf("the master reads the areas %v after the undo, want the cloud back", zs)
	}

	events := z.endAndCollect(watchers)
	for _, p := range players {
		requireClean(t, p.name, "the stream of the end and its undo", bytesOf(events[p]), needles)
	}
}

// zoneSeen is what a player reads of the combat, its log and the squares of the map.
type zoneSeen struct {
	e      *playv1.Encounter
	log    *playv1.ListCombatLogResponse
	states []byte
}

func (z *zoneTable) seenBy(p *person) zoneSeen {
	ctx := z.t.Context()
	e := must(p.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: z.campaign}))).GetEncounter()
	e.Revision = 0 // counts the changes, the end and its undo among them
	log := must(p.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	return zoneSeen{e, log, z.vision(p, z.fogMap).GetStates()}
}

func (z *zoneTable) wantSeenAs(p *person, want zoneSeen) {
	z.t.Helper()
	now := z.seenBy(p)
	if !proto.Equal(now.e, want.e) {
		z.t.Errorf("%s reads the combat %s after the undo, want %s", p.name, jsonOf(now.e), jsonOf(want.e))
	}
	if !proto.Equal(now.log, want.log) {
		z.t.Errorf("%s reads the log %s after the undo, want %s", p.name, jsonOf(now.log), jsonOf(want.log))
	}
	if !slices.Equal(now.states, want.states) {
		z.t.Errorf("%s does not see after the undo what they saw with the cloud up", p.name)
	}
}

// A hidden NPC held by a web is moved out of it by the master, which ends what the web had on it, and the undo gives it back:
// a player reads the combat, the log and the map the same before the move, after it and after the undo. The master reads the
// line of the end, the proof that one was written.
func TestAHiddenCreatureLeavingAWebTellsThePlayersNothing(t *testing.T) {
	z := newZoneTable(t, true)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	ctx := t.Context()
	z.forceMove(z.casterC, foeCol+1, foeRow)
	z.untilTurn(z.wizardC)
	z.cast(z.ana, z.wizardC, "spell:web", 2, foeCol, foeRow)
	// The area that caught it made it appear (the table's rule): the master hides it again.
	must(z.master.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.casterC, Hidden: true, IdempotencyKey: newKey(),
	})))
	players := []*person{z.ana, z.caio}
	needles := []string{z.casterName, z.caster.GetId(), z.casterC}
	before := map[*person]zoneSeen{}
	for _, p := range players {
		before[p] = z.seenBy(p)
	}
	watchers := z.streamsOf()
	z.forceMove(z.casterC, casterCol, casterRow)
	if z.leftAreaLines(z.casterC) == 0 {
		t.Fatal("the master reads no line of the end: the web held nobody hidden, and the row proves nothing")
	}
	for _, p := range players {
		requireClean(t, p.name, "the combat and log after the move", jsonOf(z.seenBy(p).log)+jsonOf(z.seenBy(p).e), needles)
		z.wantSeenAs(p, before[p])
	}
	log := must(z.master.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	must(z.master.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
	if n := z.leftAreaLines(z.casterC); n != 0 {
		t.Errorf("the master reads %d lines of the end after the undo, want none", n)
	}
	for _, p := range players {
		z.wantSeenAs(p, before[p])
	}
	events := z.endAndCollect(watchers)
	for _, p := range players {
		requireClean(t, p.name, "the stream of the move and its undo", bytesOf(events[p]), needles)
	}
}

// A character and a monster held by a web leave it in one change: the character's player reads the line of their own, and
// no line of the end that they read names the monster.
func TestACharacterAndAMonsterLeavingAWebAtOnceEachHaveTheirLine(t *testing.T) {
	z := newZoneTable(t, false)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	z.untilTurn(z.wizardC)
	z.forceMove(z.warlockC, foeCol+1, foeRow)
	z.cast(z.ana, z.wizardC, "spell:web", 2, foeCol, foeRow)
	// The warlock is put outside with no change of the combat, so the monster's move judges both at once.
	if _, err := z.pool.Exec(t.Context(), `UPDATE combatants SET grid_col = $2, grid_row = $3 WHERE id = $1`, z.warlockC, warlockCol, warlockRow); err != nil {
		t.Fatalf("move the warlock out: %v", err)
	}
	z.forceMove(z.foeC, foeCol, foeRow+6)
	if z.leftAreaLines(z.foeC)+z.leftAreaLines(z.warlockC) == 0 {
		t.Fatal("the master reads no line of an end: the row proves nothing")
	}
	var mine []string
	for _, r := range z.combatLog(z.caio, 0).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetReason() == "left_area" {
				mine = append(mine, jsonOf(en))
			}
		}
	}
	if len(mine) == 0 {
		t.Fatal("Caio reads no line of the end of his own character")
	}
	requireClean(t, z.caio.name, "the lines of the end", strings.Join(mine, "\n"), []string{z.foeName, z.foeC})
	if z.leftAreaLines(z.foeC) == 0 || z.leftAreaLines(z.warlockC) == 0 {
		t.Error("the master lacks the line of one of the two")
	}
}

// A creature that no player of darkvision sees, held by a web inside a Darkness, is moved by the master out of both into
// their sight. The line of the end is the master's (and would be the leaver's own player's): the player who now sees the
// creature reads no line of it, neither after the move nor after the undo.
func TestACreatureMovedIntoSightOutOfAWebTellsThePlayersNoEnd(t *testing.T) {
	z := newZoneTableOf(t, &hiddenCaster{level: 5, spells: []string{"spell:darkness"}})
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%v", r)
		}
	}()
	ctx := t.Context()
	z.untilTurn(z.wizardC)
	z.cast(z.ana, z.wizardC, "spell:web", 2, foeCol, foeRow)
	z.untilTurn(z.foeC) // it starts its turn in the web: the save that makes the web hold it
	z.failOpenSaves()
	if !slices.Contains(z.conditionsOf(z.ana, z.foeC), "condition:restrained") {
		t.Fatal("Ana does not read the creature held by the web: the row proves nothing")
	}
	z.untilTurn(z.casterC)
	z.cast(z.master, z.casterC, "spell:darkness", 2, foeCol, foeRow)
	if z.onTheMap(z.ana, z.foeC) {
		t.Fatal("Ana sees the creature in the Darkness: the row proves nothing")
	}
	before := z.seenBy(z.ana)
	watchers := z.streamsOf()
	z.forceMove(z.foeC, foeCol, foeRow+6)
	if !z.onTheMap(z.ana, z.foeC) || z.leftAreaLines(z.foeC) == 0 {
		t.Fatal("the creature is not in Ana's sight or the master reads no line of the end: the row proves nothing")
	}
	for _, p := range []*person{z.ana, z.caio} {
		now := z.seenBy(p)
		requireClean(t, p.name, "the log and combat after the move into sight", jsonOf(now.log)+jsonOf(now.e), []string{"left_area"})
	}
	if now := z.seenBy(z.ana); !proto.Equal(now.log, before.log) {
		t.Errorf("Ana reads the log %s after the move, want %s", jsonOf(now.log), jsonOf(before.log))
	}
	log := must(z.master.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	must(z.master.combat.UndoLastAction(ctx, rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: log.GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
	if n := z.leftAreaLines(z.foeC); n != 0 {
		t.Errorf("the master reads %d lines of the end after the undo, want none", n)
	}
	// The undo of a move she now sees moves the number of her log, web or no web: the lines are what is compared.
	after := z.seenBy(z.ana)
	after.log.LastSeq = before.log.GetLastSeq()
	if !proto.Equal(after.log, before.log) || !proto.Equal(after.e, before.e) || !slices.Equal(after.states, before.states) {
		t.Errorf("Ana reads %s and %s after the undo, want %s and %s", jsonOf(after.log), jsonOf(after.e), jsonOf(before.log), jsonOf(before.e))
	}
	events := z.endAndCollect(watchers)
	for _, p := range []*person{z.ana, z.caio} {
		requireClean(t, p.name, "the stream of the move and its undo", bytesOf(events[p]), []string{"left_area"})
	}
}

// failOpenSaves has the master fail every saving throw of an effect that waits.
func (z *zoneTable) failOpenSaves() {
	ctx := z.t.Context()
	e := must(z.master.combat.GetEncounter(ctx, rq(&playv1.GetEncounterRequest{CampaignId: z.campaign}))).GetEncounter()
	for _, w := range e.GetReactionWindows() {
		if w.GetKind() == playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE {
			must(z.master.lasting.RollEffectSave(ctx, rq(&playv1.RollEffectSaveRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), WindowId: w.GetId(), IdempotencyKey: newKey(), Roll: &playv1.RollEffectSaveRequest_D20Face{D20Face: 1},
			})))
		}
	}
}

// leftAreaLines counts the lines the master reads that say what was on the combatant ended because it left the area.
func (z *zoneTable) leftAreaLines(combatantID string) (n int) {
	log := must(z.master.combat.ListCombatLog(z.t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()})))
	for _, r := range log.GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetReason() == "left_area" && en.GetTargetId() == combatantID {
				n++
			}
		}
	}
	return n
}
