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

// An answer held for a Legendary Resistance the master passes: the Prone it gives is a source only then, and outlives the effect's.
func TestTheProneOfAHeldAnswerOutlivesTheEffectThatGaveTheSameCondition(t *testing.T) {
	t.Parallel()
	a, e, _ := riderDragonFight(t, adultRedDragon)
	wantHit(t, "the Extra Attack", a.mustAttack(t, a.caio, e, "Toren", unarmed, "Draco", d20(15)), hit)
	if _, err := a.action(t, a.caio, e, "Toren", flurry); err != nil {
		t.Fatalf("Flurry of Blows error = %v", err)
	}
	wantHit(t, "a flurry strike", a.mustAttack(t, a.caio, e, "Toren", unarmed, "Draco", d20(15)), hit)
	effect := a.giveByEffect(t, e, proneCondition, "Draco")
	a.h.roller.queue(1)
	if _, err := a.useRider(t, a.caio, e, a.riderOffers(t)[playv1.HitRiderKind_HIT_RIDER_KIND_OPEN_HAND], proneChoice); err != nil {
		t.Fatalf("UseHitRider() error = %v", err)
	}
	w := a.windowOf(t, a.master, resistKind)
	if w == nil {
		t.Fatal("the answer is not held for the master")
	}
	a.wantOwn(t, e, "while it waits", "Draco")
	if _, err := a.resistUse(t, a.master, e, w); err != nil {
		t.Fatalf("AnswerReaction() error = %v", err)
	}
	a.wantOwn(t, e, "after the answer", "Draco", proneCondition)
	a.endByID(t, e, effect)
	a.wantHas(t, "after the effect", "Draco", proneCondition, true)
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
	w := newUndoWatch(t, a)
	w.run(t, "a spell that gives what an effect gives already", nil, func() {
		cast()
		a.wantOwn(t, e, "after the cast", "Goblin", stunnedCondition)
	})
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

// Standing up takes Prone off and leaves its effect: the master's list, which has no Prone to take off, ends no effect.
func TestTheMastersListEndsNoEffectOfAConditionStoodUpFrom(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	e = a.passTo(t, e, "Toren")
	effect := a.giveByEffect(t, e, proneCondition, "Toren")
	if _, err := a.standUp(t, a.caio, e, "Toren"); err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
	a.setConditions(t, e, "Toren", blindedCondition)
	res, err := a.master.lasting.ListLastingEffects(t.Context(), connect.NewRequest(&playv1.ListLastingEffectsRequest{CampaignId: a.campaignID, EncounterId: e.GetId()}))
	if err != nil {
		t.Fatalf("ListLastingEffects() error = %v", err)
	}
	if !slices.ContainsFunc(res.Msg.GetEffects(), func(card *playv1.LastingEffect) bool { return card.GetId() == effect }) {
		t.Error("the effect that gave Prone ended with the mark of another condition")
	}
}

// The fall at 0 hit points is a source of its own of the Prone an effect gives.
func TestAFallOutlivesTheEffectThatGaveProne(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	effect := a.giveByEffect(t, e, proneCondition, "Toren")
	a.hurt(t, a.toren, 0)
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

// Two traps one step of a big creature fires: the undo of the second leaves the first's source.
func TestTheUndoOfASecondFiringKeepsTheFirstsSource(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	r.trap(t, "Fosso", 9, 7, proneTrap)
	r.trap(t, "Alçapão", 9, 8, proneTrap)
	bigToren(t, r)
	e := r.get(t, r.master)
	effect := r.giveByEffect(t, e, proneCondition, "Toren")
	fired := r.eventCount(t, eventTrapTriggered)
	r.mustMove(t, r.caio, "Toren", 8, 7)
	if n := r.eventCount(t, eventTrapTriggered) - fired; n != 2 {
		t.Fatalf("the step fired %d traps, want both", n)
	}
	r.wantOwn(t, e, "after the move", "Toren", proneCondition)
	r.undoLast(t)
	r.wantOwn(t, e, "after the second firing's undo", "Toren", proneCondition)
	r.undoLast(t)
	r.wantOwn(t, e, "after the first firing's undo", "Toren")
	r.endByID(t, e, effect)
	r.wantHas(t, "after the effect", "Toren", proneCondition, false)
}
