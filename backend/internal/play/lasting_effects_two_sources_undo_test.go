package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The second sources of a condition that an effect gives, one for each road, and what the undo of each leaves.
// These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	stunnedCondition     = "condition:stunned"
	unconsciousCondition = "condition:unconscious"
)

func (a *armed) wantOwn(t *testing.T, e *playv1.Encounter, when, label string, want ...string) {
	t.Helper()
	if got := a.ownOf(t, e, label); !slices.Equal(got, want) {
		t.Errorf("%s: own_conditions of %s = %v, want %v", when, label, got, want)
	}
}

// proneTrap is a trap that knocks prone.
func proneTrap(s *mapsv1.TrapSpec) {
	s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: proneCondition}}}
}

// A cast held by a Counterspell that is passed: the answer's undo leaves what the cast gave, and the cast's takes it.
func TestTheUndoOfAHeldCastTakesItsOwnSourceAndTheAnswersDoesNot(t *testing.T) {
	t.Parallel()
	a, e := monsterFightOn(t, newHPCasters(t), mageKey, "Mago")
	a.pensantusTurn(t, e)
	effect := a.giveByEffect(t, e, stunnedCondition, "Goblin")
	if _, err := a.cast(t, a.ana, e, "Pensantus", wordStun, slotOfLevel(8), a.at(t, "Goblin"), noCastRoll); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if w == nil {
		t.Fatal("no Counterspell window: the cast was not held")
	}
	a.mustAnswer(t, a.master, e, w.GetId(), passAnswer)
	a.wantOwn(t, e, "after the cast", "Goblin", stunnedCondition)
	a.undoLast(t, e)
	a.wantOwn(t, e, "after the answer's undo", "Goblin", stunnedCondition)
	a.undoLast(t, e)
	a.wantOwn(t, e, "after the cast's undo", "Goblin")
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", stunnedCondition, false)
}

// A spell that gives a condition an effect gives is a source of its own, which its undo takes away.
func TestASpellIsASecondSourceUntilItIsUndone(t *testing.T) {
	t.Parallel()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	a.passTo(t, e, "Pensantus")
	effect := a.giveByEffect(t, e, stunnedCondition, "Goblin")
	cast := func() {
		a.mustCast(t, a.ana, e, "Pensantus", wordStun, slotOfLevel(8), a.at(t, "Goblin"), noCastRoll)
	}
	cast()
	a.wantOwn(t, e, "after the cast", "Goblin", stunnedCondition)
	a.undoLast(t, e)
	a.wantOwn(t, e, "after the undo", "Goblin")
	cast()
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", stunnedCondition, true)
}

// The Prone that comes with Unconscious stands by itself, also when an effect gave Prone before.
func TestTheProneOfAnEffectsUnconsciousStandsByItself(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	prone := a.giveByEffect(t, e, proneCondition, "Goblin")
	asleep := a.giveByEffect(t, e, unconsciousCondition, "Goblin")
	a.endByID(t, e, prone)
	a.wantHas(t, "after the Prone effect", "Goblin", proneCondition, true)
	a.endByID(t, e, asleep)
	a.wantHas(t, "after the Unconscious effect", "Goblin", proneCondition, true)
}

// The fall at 0 hit points is a source of its own of the Prone an effect gives.
func TestAFallOutlivesTheEffectThatGaveProne(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	effect := a.giveByEffect(t, e, proneCondition, "Toren")
	if _, err := a.adjustHP(t, e, "Toren", damageHP(a.vitals(t, a.toren).GetHitPointsCurrent())); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Toren", proneCondition, true)
}

// A mark made after a stand up, while the effect's row still gives Prone, is a source of its own.
func TestAMarkAfterAStandUpOutlivesTheEffect(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	e = a.passTo(t, e, "Toren")
	effect := a.giveByEffect(t, e, proneCondition, "Toren")
	if _, err := a.standUp(t, a.caio, e, "Toren"); err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
	a.wantHas(t, "after standing up", "Toren", proneCondition, false)
	a.setConditions(t, e, "Toren", proneCondition)
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Toren", proneCondition, true)
}

// Taking a condition with two sources off the master's list ends both.
func TestTheMastersListEndsBothSourcesOfACondition(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.setConditions(t, e, "Goblin", restrainedCondition)
	a.giveByEffect(t, e, restrainedCondition, "Goblin")
	a.setConditions(t, e, "Goblin")
	a.wantHas(t, "after the list", "Goblin", restrainedCondition, false)
	a.wantOwn(t, e, "after the list", "Goblin")
	if cardOf(t, byLabel(t, a.get(t, a.master), "Goblin"), restrainedCondition) != nil || a.markCard(t, e, "Goblin", restrainedCondition) != "" {
		t.Error("after the list: a card of the condition is left")
	}
}

// A grip that replaces one that restrained takes the restraint of the first with it.
func TestAReplacedGripLeavesNoRestraintOfItsOwn(t *testing.T) {
	t.Parallel()
	c := constricted(t)
	effect := c.giveByEffect(t, c.e, restrainedCondition, "Toren")
	c.wantOwn(t, c.e, "with the grip and the effect", "Toren", restrainedCondition)
	if _, err := c.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, "Brisa"), IdempotencyKey: newKey(), Col: 3, Row: 4,
	})); err != nil {
		t.Fatalf("MoveCombatant(Brisa) error = %v", err)
	}
	c.passTo(t, c.e, "Brisa")
	started := c.mustStart(t, c.bia, func(r *playv1.StartContestRequest) {
		c.h.roller.queue(18)
		r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Brisa"), c.id(t, "Toren"), playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE
	})
	c.mustRespond(t, c.caio, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2)
	c.wantOwn(t, c.e, "after the second grip", "Toren")
	c.endByID(t, c.e, effect)
	c.wantHas(t, "after the effect", "Toren", restrainedCondition, false)
}

// A rider's hit that knocks prone is a source of its own.
func TestAnOpenHandsProneOutlivesTheEffectThatGaveTheSameCondition(t *testing.T) {
	t.Parallel()
	a, e, offers := riderMonkFight(t)
	effect := a.giveByEffect(t, e, proneCondition, "Goblin")
	a.h.roller.queue(1)
	if _, err := a.useRider(t, a.caio, e, offers[playv1.HitRiderKind_HIT_RIDER_KIND_OPEN_HAND], playv1.HitRiderChoice_HIT_RIDER_CHOICE_PRONE); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Goblin", proneCondition, true)
}

// A rider thrown off its mount is knocked prone by a source of its own.
func TestAThrownRidersProneOutlivesTheEffectThatGaveTheSameCondition(t *testing.T) {
	t.Parallel()
	c, e := defeatedMount(t)
	effect := c.giveByEffect(t, e, proneCondition, "Toren")
	w := c.windowOf(t, c.caio, reactionDismount)
	if w == nil {
		t.Fatal("no dismount window")
	}
	c.mustAnswer(t, c.caio, e, w.GetId(), passAnswer)
	c.endByID(t, e, effect)
	c.wantHas(t, "after the effect", "Toren", proneCondition, true)
}

// Two traps one step fires: the undo of the second leaves the first's source.
func TestTheUndoOfASecondFiringKeepsTheFirstsSource(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	e := r.fight(t)
	effect := r.giveByEffect(t, e, proneCondition, "Toren")
	r.trap(t, "Fosso", 8, 7, proneTrap)
	r.trap(t, "Alçapão", 8, 7, proneTrap)
	if _, err := r.moveResult(t, r.caio, "Toren", 9, 7); err != nil {
		t.Fatalf("MoveCombatant() error = %v", err)
	}
	r.wantOwn(t, e, "after the move", "Toren", proneCondition)
	r.undoLast(t)
	r.wantOwn(t, e, "after the second firing's undo", "Toren", proneCondition)
	r.undoLast(t)
	r.wantOwn(t, e, "after the first firing's undo", "Toren")
	r.endByID(t, e, effect)
	r.wantHas(t, "after the effect", "Toren", proneCondition, false)
}

// A puzzle's trap in a combat is a source of its own, which the undo of its firing takes away.
func TestTheUndoOfAPuzzlesTrapTakesItsSource(t *testing.T) {
	t.Parallel()
	p := newPuzzleTable(t)
	x, y := sq(8, 8) // Brisa's square
	spec := aTrap()
	proneTrap(spec)
	res, err := p.mc(p.master).CreateMapPoint(t.Context(), connect.NewRequest(&mapsv1.CreateMapPointRequest{
		CampaignId: p.campaignID, MapId: p.mapID, Kind: mapsv1.MapPointKind_MAP_POINT_KIND_TRAP, Name: "Dardos", XBp: x, YBp: y, Trap: spec,
	}))
	if err != nil {
		t.Fatalf("CreateMapPoint() error = %v", err)
	}
	rid := p.riddle(t, "Enigma", onWrong(func(o *playv1.PuzzleOnWrong) {
		o.Trap = &playv1.PuzzleTrapTarget{MapId: p.mapID, PointId: res.Msg.GetPoint().GetId()}
	}))
	p.show(t, rid.GetId())
	e := p.threeAndAGoblin(t)
	effect := p.giveByEffect(t, e, proneCondition, "Brisa")
	p.mustMove(t, p.ana, rid.GetId(), riddleMove("luz"))
	p.wantOwn(t, e, "after the firing", "Brisa", proneCondition)
	p.undoLast(t, e)
	p.wantOwn(t, e, "after the undo", "Brisa")
	p.endByID(t, e, effect)
	p.wantHas(t, "after the effect", "Brisa", proneCondition, false)
}
