package play

import (
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Landing: a move to the creature's own square on foot, by one in the air that
// may walk. It is no movement: nothing is spent and nothing that a move sets off
// happens, but an area on the ground is entered. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// wantLanded checks the newest move line u reads.
func wantLanded(t *testing.T, c *cave, u *user) {
	t.Helper()
	got := lastMove(t, c.log(t, u, c.get(t, u)))
	if got == nil || !got.GetLanded() || got.GetDistanceDft() != 0 || got.GetSpentDft() != 0 {
		t.Errorf("the log = %v, want a landing of no distance and nothing spent", got)
	}
}

// Red: nothing spent, the log says it landed, and the undo puts it back in the
// air.
func TestACreatureInTheAirLandsOnItsOwnSquare(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 30, 30)
	c.mustMove(t, c.caio, "Toren", 6, 7, inMode(modeWalk))
	wantUsed(t, c, 0)
	wantAir(t, c, false)
	for _, u := range []*user{c.master, c.caio, c.ana} {
		wantLanded(t, c, u)
	}
	c.undoLast(t)
	wantAir(t, c, true)
}

// Red: it is allowed with nothing left on foot.
func TestLandingNeedsNoMovementLeftOnFoot(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 10, 80)
	c.mustMove(t, c.caio, "Toren", 8, 7, inMode(modeFly))
	c.mustMove(t, c.caio, "Toren", 8, 7, inMode(modeWalk))
	wantUsed(t, c, 100)
	wantAir(t, c, false)
}

// Red: a prone creature in the air lands and crawls from then on.
func TestAProneFlierThatLandsCrawls(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 30, 60)
	conditioned("Toren", "condition:prone")(t, c)
	c.mustMove(t, c.caio, "Toren", 6, 7, inMode(modeWalk))
	wantUsed(t, c, 0)
	wantAir(t, c, false)
	if !c.who(t, c.master, "Toren").GetCrawling() {
		t.Error("the landed prone creature is not said to crawl")
	}
}

// Control: a move of no distance in the air, or by a creature on the ground, is
// refused as today.
func TestAMoveToTheOwnSquareIsOtherwiseRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		fly  int
		mode playv1.MoveMode
		air  bool
	}{
		"flying":             {30, modeFly, true},
		"a landed flier":     {30, modeWalk, false},
		"a creature on foot": {0, modeWalk, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := modeCave(t, 30, tc.fly)
			c.setAirborne(t, "Toren", tc.air)
			_, err := c.move(t, c.caio, "Toren", 6, 7, inMode(tc.mode))
			wantCode(t, name, err, connect.CodeInvalidArgument)
			wantUsed(t, c, 0)
		})
	}
}

// Red: a landing offers no opportunity attack, with an enemy beside.
func TestALandingDrawsNoOpportunityAttack(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 30, 30)
	c.mustMove(t, c.master, "Goblin 1", 6, 8)
	c.mustMove(t, c.caio, "Toren", 6, 7, inMode(modeWalk))
	if got := c.offersOf(t, c.master); len(got) != 0 {
		t.Errorf("offers = %v, want none", got)
	}
}

// Red: a landing triggers no trap.
func TestALandingTriggersNoTrap(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.fight(t)
	r.givenSpeeds(t, "Toren", 30, 30)
	pit := r.trap(t, "Fosso de Ensaio", 6, 7)
	r.mustMove(t, r.caio, "Toren", 6, 7, inMode(modeWalk))
	if n := r.eventCount(t, eventTrapTriggered); n != 0 {
		t.Errorf("trap_triggered events = %d, want 0", n)
	}
	if rev := r.revealedTo(t, pit.GetId()); len(rev) != 0 {
		t.Errorf("the trap is revealed to %v, want nobody", rev)
	}
}

// Red: the walk before a landing is no running start: the long jump is held to
// the standing 8 ft.
func TestALandingKeepsNoRunningStart(t *testing.T) {
	t.Parallel()
	c := modeCave(t, 30, 30)
	c.mustMove(t, c.caio, "Toren", 8, 7, inMode(modeWalk))
	c.setAirborne(t, "Toren", true)
	c.mustMove(t, c.caio, "Toren", 8, 7, inMode(modeWalk))
	_, err := c.move(t, c.caio, "Toren", 10, 7, jumpTo(longKind))
	if b := wantEncounterBlocked(t, err, reasonTooFar); b.GetJumpLimitDft() != 80 || b.GetJumpRunningStart() {
		t.Errorf("limit %d, running %v; want 80 and false", b.GetJumpLimitDft(), b.GetJumpRunningStart())
	}
}

// zoneSaveAsked is the save a zone asks Toren's player, or nil.
func (c *cave) zoneSaveAsked(t *testing.T) *playv1.ReactionWindow {
	t.Helper()
	return c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
}

// answerZoneSave rolls the save asked, with the face.
func (c *cave) answerZoneSave(t *testing.T, w *playv1.ReactionWindow, face int32) {
	t.Helper()
	if w == nil {
		t.Fatal("Toren's player is asked no save, want the zone's")
	}
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(face)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

// Red: landing in Grease is entering it: the save is asked. Toren is put over the
// grease by the table, so that nothing asked him before.
func TestLandingInGreaseIsEnteringIt(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.castGrease(t, greaseOrigin)
	c.passTo(t, c.get(t, c.master), "Toren")
	flying("Toren", 80)(t, c)
	c.execSQL(t, `UPDATE combatants SET grid_col = $2, grid_row = 7 WHERE id = $1`, c.id(t, "Toren"), greaseOrigin)
	c.mustMove(t, c.caio, "Toren", greaseOrigin, 7, inMode(modeWalk))
	c.answerZoneSave(t, c.zoneSaveAsked(t), 2)
	if !c.isProne(t, "Toren") {
		t.Error("Toren landed in the grease, failed the save and is not prone")
	}
	if got, want := c.zoneReasons(t, greaseKey), []string{"zone_enter"}; !slices.Equal(got, want) {
		t.Errorf("reasons = %v, want %v", got, want)
	}
}

// Red: a Web already held the flier in the air: landing in it does not enter it
// again. Its save is asked once, on flying in.
func TestLandingInAWebDoesNotEnterItTwice(t *testing.T) {
	t.Parallel()
	c := webFlier(t)
	c.mustMove(t, c.caio, "Toren", 17, 5)
	c.answerZoneSave(t, c.zoneSaveAsked(t), 20)
	c.mustMove(t, c.caio, "Toren", 17, 5, inMode(modeWalk))
	wantAir(t, c, false)
	if c.zoneSaveAsked(t) != nil {
		t.Error("the landing asks the web's save again")
	}
}

// Red: a hidden creature's landing reaches a player with no line and no changed
// state.
func TestAHiddenCreaturesLandingTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.mustMove(t, c.master, "Ogro", 9, 7)
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.hide(t, "Ogro")
	players := []*user{c.caio, c.ana, c.bia}
	read := func(u *user) string {
		t.Helper()
		e := c.get(t, u)
		e.Revision = 0
		return asJSONAny(t, e) + asJSONAny(t, c.log(t, u, e))
	}
	before := make([]string, len(players))
	for i, u := range players {
		before[i] = read(u)
	}
	if _, err := c.move(t, c.master, "Ogro", 9, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the master's landing of the Ogro = %v", err)
	}
	wantLanded(t, c, c.master)
	for i, u := range players {
		got := read(u)
		if got != before[i] {
			t.Errorf("a player's reply changed:\n%s\nwas\n%s", got, before[i])
		}
		if strings.Contains(got, `"landed"`) {
			t.Errorf("a player's reply speaks of a landing: %s", got)
		}
	}
}

// A mounted creature that lands carries its rider, and the undo gives both back.
func TestAMountThatLandsCarriesItsRider(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.sitOn(t, "Toren", "Ogro")
	c.givenSpeeds(t, "Ogro", 40, 60)
	before := c.rideRowOf(t, "Toren")
	if _, err := c.move(t, c.master, "Ogro", 7, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the landing of the mount = %v", err)
	}
	wantLanded(t, c, c.master)
	if c.who(t, c.master, "Ogro").GetAirborne() {
		t.Error("the mount is still in the air")
	}
	if got := c.rideRowOf(t, "Toren"); got != before {
		t.Errorf("the rider = %+v, want %+v", got, before)
	}
	c.undoLast(t)
	if !c.who(t, c.master, "Ogro").GetAirborne() {
		t.Error("the undo did not put the mount back in the air")
	}
	if got := c.rideRowOf(t, "Toren"); got != before {
		t.Errorf("after the undo the rider = %+v, want %+v", got, before)
	}
}

// Landing on Spike Growth hurts for the one square landed on.
func TestLandingOnSpikesHurtsForThatSquare(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	c.castSpikes(t, 14, 7)
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.mustMove(t, c.master, "Ogro", 13, 7)
	c.passTo(t, c.get(t, c.master), "Ogro")
	if _, err := c.move(t, c.master, "Ogro", 13, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the landing of the Ogro = %v", err)
	}
	if got := c.spikeDamagesOf(t, "Ogro"); len(got) != 1 {
		t.Errorf("damages = %v, want one, for the square landed on", got)
	}
}

// airOf is Combatant.airborne of the label as the master reads it.
func (c *cave) airOf(t *testing.T, label string) bool {
	t.Helper()
	return c.who(t, c.master, label).GetAirborne()
}

// landedMount has Toren, who flies, on the Ogro, which was in the air and landed.
func landedMount(t *testing.T) *cave {
	t.Helper()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.sitOn(t, "Toren", "Ogro")
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.givenSpeeds(t, "Toren", 30, 60)
	if _, err := c.move(t, c.master, "Ogro", 7, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the landing of the mount = %v", err)
	}
	return c
}

// A rider that flies, dismounted from a landed mount, is on the ground, pays half of its walking speed, and the undo gives
// back its own airborne.
func TestARiderThatFliesDismountsFromALandedMountOntoTheGround(t *testing.T) {
	t.Parallel()
	c := landedMount(t)
	if _, err := c.dismountAs(t, c.caio, "Toren", 6, 7); err != nil {
		t.Fatalf("DismountCombatant() error = %v", err)
	}
	if c.airOf(t, "Toren") {
		t.Error("Toren got off a landed mount into the air")
	}
	wantUsed(t, c, 150)
	c.undoLast(t)
	if !c.riderRow(t, "Toren") { // read from the row: on the mount again, it reads as the mount
		t.Error("the undo did not give back Toren's own airborne")
	}
}

// A rider whose mount is removed from the combat stands as the mount stood.
func TestARiderOfARemovedMountStandsAsTheMountStood(t *testing.T) {
	t.Parallel()
	c := landedMount(t)
	if _, err := c.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, "Ogro"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	if c.airOf(t, "Toren") {
		t.Error("the rider of a removed, landed mount is in the air")
	}
}

// The landing of a hidden mount changes nothing in the encounter its rider's player reads.
func TestAHiddenMountsLandingChangesNothingItsRidersPlayerReads(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.sitOn(t, "Toren", "Ogro")
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.givenSpeeds(t, "Toren", 30, 60)
	c.hide(t, "Ogro")
	read := func() *playv1.Encounter {
		e := c.get(t, c.caio)
		e.Revision = 0 // the landing is a change of the combat, which counts it
		return e
	}
	before := read()
	if _, err := c.move(t, c.master, "Ogro", 7, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the landing of the hidden mount = %v", err)
	}
	if after := read(); !proto.Equal(before, after) {
		t.Errorf("Toren's player reads %v, want what it read before, %v", after, before)
	}
}

// A creature that dismounts stands as its mount stood: on the ground from a grounded mount. The undo gives back what it was.
func TestADismountFromAGroundedMountStandsOnTheGround(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.givenSpeeds(t, "Toren", 30, 60)
	c.sitOn(t, "Toren", "Ogro")
	if _, err := c.dismountAs(t, c.caio, "Toren", 6, 7); err != nil {
		t.Fatalf("DismountCombatant() error = %v", err)
	}
	if c.airOf(t, "Toren") {
		t.Error("Toren got off a grounded mount into the air")
	}
	c.undoLast(t)
	if !c.riderRow(t, "Toren") { // read from the row: on the mount again, it reads as the mount
		t.Error("the undo did not give back Toren's own airborne")
	}
}

// A hidden mount's landing under a rider the players see sends them no move of the rider: nothing of it changed.
func TestAHiddenMountsLandingSendsNoMoveOfItsRider(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.sitOn(t, "Toren", "Ogro")
	c.givenSpeeds(t, "Ogro", 40, 60)
	c.hide(t, "Ogro")
	ws := []*watcher{c.caio.watch(t, c.campaignID), c.ana.watch(t, c.campaignID)}
	for _, w := range ws {
		w.ready(t)
	}
	if _, err := c.move(t, c.master, "Ogro", 7, 7, inMode(modeWalk)); err != nil {
		t.Fatalf("the landing of the hidden mount = %v", err)
	}
	for i, heard := range c.streamsHeard(t, ws...) {
		for _, ev := range heard {
			if m := ev.GetCombatantMoved(); m != nil {
				t.Errorf("player %d heard a move: %v", i, m)
			}
		}
	}
}
