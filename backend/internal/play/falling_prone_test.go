package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A creature that falls unconscious falls prone, and stays prone until it stands up (SRD 5.1,
// Unconscious and Prone). These tests need the database.

// newFallRig is the cave with traps: Toren a fighter, Pensantus a wizard with Sleep, Brisa a
// cleric with Healing Word. The Capitão acts first next to Toren, the Goblin stands 30 ft away.
func newFallRig(t *testing.T) (*trapRig, *playv1.Encounter) {
	t.Helper()
	r := newTrapRigOn(t, newCaveFrom(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			abilities(10, 14, 12, 10, 8), nil, []string{fireBolt}, []string{sleepSpell}, []string{sleepSpell})
		a.bri = a.bia.castingHero(t, a.campaignID, "Brisa", classLevel("class:cleric", 3, "subclass:life"),
			abilities(10, 16, 14, 16, 8), []string{sacredFlame}, nil, []string{healingWord}, "")
	}))
	e := r.fallFight(t)
	return r, e
}

func (r *trapRig) fallFight(t *testing.T) *playv1.Encounter {
	t.Helper()
	return r.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: r.capitao.GetId()}, {CharacterId: r.goblin.GetId()}},
		npcRolls: []int{20, 1},
		players:  map[string]int32{"Brisa": 15, "Toren": 10, "Pensantus": 5},
		reveal:   []string{"Capitão Goblin", "Goblin"},
		at: map[string][2]int32{
			"Toren": {6, 7}, "Capitão Goblin": {7, 7}, "Goblin": {12, 7}, "Brisa": {4, 7}, "Pensantus": {3, 9},
		},
	})
}

// dropToren sets Toren to 1 hit point and has the Capitão's sword take him to 0.
func (r *trapRig) dropToren(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	r.correct(t, r.toren, hpIs(1))
	hit := r.mustAttack(t, r.master, e, "Capitão Goblin", sword, "Toren", d20(19))
	id := hit.GetPendingDamage().GetId()
	r.mustDamage(t, r.master, e, id, typedDamage(5))
	if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
		t.Fatalf("apply the sword: %v", err)
	}
}

// wantProne stops the test when the combatant is not prone as expected.
func (a *armed) wantProne(t *testing.T, label string, want bool) {
	t.Helper()
	if got := hasCondition(a.get(t, a.master), t, label, proneC); got != want {
		t.Fatalf("%s prone = %v, want %v (conditions %v)", label, got, want, byLabel(t, a.get(t, a.master), label).GetConditions())
	}
}

func listedKinds(sources []*playv1.AdvantageSource) []playv1.AdvantageSourceKind {
	var out []playv1.AdvantageSourceKind
	for _, s := range sources {
		out = append(out, s.GetKind())
	}
	return out
}

// wantStraightShot has the Goblin shoot Toren from 30 ft: a straight roll listing both sources.
func (r *trapRig) wantStraightShot(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	e = r.passTo(t, e, "Goblin")
	roll := r.mustAttack(t, r.master, e, "Goblin", shortBow, "Toren", inAppRoll).GetRoll()
	if roll.GetMode() != playv1.RollMode_ROLL_MODE_NORMAL {
		t.Errorf("the archer 30 ft away rolls with %v, want a straight d20", roll.GetMode())
	}
	kinds := listedKinds(roll.GetSources())
	for _, k := range []playv1.AdvantageSourceKind{
		playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_PRONE_TARGET, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_UNCONSCIOUS_TARGET,
	} {
		if !slices.Contains(kinds, k) {
			t.Errorf("the archer's sources = %v, want %v among them", kinds, k)
		}
	}
}

func (r *trapRig) wantCloseCritical(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	e = r.passTo(t, e, "Capitão Goblin")
	r.h.roller.queue(19, 19)
	res := r.mustAttack(t, r.master, e, "Capitão Goblin", sword, "Toren", inAppRoll)
	if res.GetRoll().GetMode() != playv1.RollMode_ROLL_MODE_ADVANTAGE || !res.GetPendingDamage().GetCritical() {
		t.Errorf("within 5 ft: mode %v, critical %v; want advantage and a critical hit", res.GetRoll().GetMode(), res.GetPendingDamage().GetCritical())
	}
}

func TestACharacterThatDropsToZeroIsProneForTheAttacks(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.dropToren(t, e)
	r.wantProne(t, "Toren", true)
	r.wantStraightShot(t, e)
	r.wantCloseCritical(t, e)
}

func TestAHealedCharacterStaysProneAndStandsUpForHalfItsSpeed(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.dropToren(t, e)
	r.wantProne(t, "Toren", true)
	e = r.passTo(t, e, "Brisa")
	r.h.roller.queue(4)
	r.mustCast(t, r.bia, e, "Brisa", healingWord, slotOfLevel(1), r.at(t, "Toren"), noCastRoll)
	r.mustDamage(t, r.bia, e, r.firstPending(t), inAppDamage) // the heal lands when its die is rolled
	if got := r.vitals(t, r.toren).GetHitPointsCurrent(); got == 0 {
		t.Fatal("Healing Word left Toren at 0 hit points")
	}
	r.wantProne(t, "Toren", true)
	e = r.passTo(t, e, "Toren")
	if got := byLabel(t, r.get(t, r.caio), "Toren").GetStandUpCostDft(); got != 150 {
		t.Errorf("stand up cost = %d tenths of a foot, want 150 (half of 30 ft)", got)
	}
	res, err := r.standUp(t, r.caio, e, "Toren")
	if err != nil {
		t.Fatalf("StandUp() error = %v", err)
	}
	if res.GetMovementLeftDft() != 150 {
		t.Errorf("movement left after standing = %d, want 150", res.GetMovementLeftDft())
	}
}

func TestUndoOfTheDamageThatDroppedACharacterTakesProneBackOff(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.dropToren(t, e)
	r.wantProne(t, "Toren", true)
	if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	r.wantProne(t, "Toren", false)
	if got := r.vitals(t, r.toren).GetHitPointsCurrent(); got != 1 {
		t.Errorf("Toren has %d hit points after the undo, want 1", got)
	}
}

func TestTheMastersCorrectionToZeroInACombatMakesTheCharacterProne(t *testing.T) {
	t.Parallel()
	r, _ := newFallRig(t)
	r.correct(t, r.toren, hpIs(0))
	r.wantProne(t, "Toren", true)
}

func TestACharacterThatJoinsACombatAtZeroIsProne(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newCave(t))
	r.correct(t, r.toren, hpIs(0))
	r.fallFight(t)
	r.wantProne(t, "Toren", true)
}

// fallRoute makes label fall unconscious, with its hit points left.
type fallRoute struct {
	name, label string
	apply       func(t *testing.T, r *trapRig, e *playv1.Encounter)
	undoable    bool
}

func fallBySleep(t *testing.T, r *trapRig, e *playv1.Encounter) {
	t.Helper()
	e = r.passTo(t, e, "Pensantus")
	r.h.roller.queue(8, 8, 8, 8, 8)
	r.mustCast(t, r.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), r.at(t, "Goblin"), poolInApp)
}

func fallByTrap(t *testing.T, r *trapRig, _ *playv1.Encounter) {
	t.Helper()
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}}}
	})
	toren := r.id(t, "Toren")
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{toren} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
}

func fallByHand(t *testing.T, r *trapRig, e *playv1.Encounter) {
	t.Helper()
	r.setConditions(t, e, "Goblin", unconsciousC)
}

func fallByEffect(t *testing.T, r *trapRig, e *playv1.Encounter) {
	t.Helper()
	r.mustAddEffect(t, e, unconsciousC, []string{"Goblin"}, nil)
}

func TestACreatureMadeUnconsciousFallsProne(t *testing.T) {
	t.Parallel()
	for _, route := range []fallRoute{
		{"Sleep", "Goblin", fallBySleep, true},
		{"a trap", "Toren", fallByTrap, true},
		{"the master", "Goblin", fallByHand, true},
		{"an effect", "Goblin", fallByEffect, false},
	} {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			r, e := newFallRig(t)
			route.apply(t, r, e)
			if !hasCondition(r.get(t, r.master), t, route.label, unconsciousC) {
				t.Fatalf("%s is not unconscious", route.label)
			}
			r.wantProne(t, route.label, true)
			if !route.undoable {
				return
			}
			if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
				t.Fatalf("UndoLastAction() error = %v", err)
			}
			r.wantProne(t, route.label, false)
		})
	}
}

// The master's own list is taken as sent: it can lift Prone from an unconscious creature.
func TestTheMasterCanTakeProneOffAnUnconsciousCreature(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.setConditions(t, e, "Goblin", unconsciousC)
	r.wantProne(t, "Goblin", true)
	r.setConditions(t, e, "Goblin", unconsciousC)
	r.wantProne(t, "Goblin", false)
	if !hasCondition(r.get(t, r.master), t, "Goblin", unconsciousC) {
		t.Error("the goblin lost Unconscious, want only Prone taken off")
	}
}

// Guard: Relentless Endurance keeps the half-orc up, so it does not fall.
func TestGuardRelentlessEnduranceKeepsTheHalfOrcStanding(t *testing.T) {
	t.Parallel()
	a, e := raceFight(t, "race:half-orc", "class:fighter", 1)
	a.passTo(t, e, "Goblin")
	a.correct(t, a.toren, hpIs(1))
	id := goblinHitsRagna(t, a, e, 4)
	if _, err := a.settle(t, a.master, e, id, true); err != nil {
		t.Fatalf("apply the damage: %v", err)
	}
	if got := a.vitals(t, a.toren).GetHitPointsCurrent(); got != 1 {
		t.Fatalf("the half-orc has %d hit points, want 1", got)
	}
	a.wantProne(t, "Ragna", false)
}

// Guard: an NPC at 0 hit points is defeated, not unconscious, and gets no Prone.
func TestGuardADefeatedNPCGetsNoProne(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	if _, err := r.adjustHP(t, e, "Goblin", damageHP(200)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	r.wantProne(t, "Goblin", false)
}

// The effect that put it unconscious ends: it wakes prone.
func TestACreatureWakesProneWhenTheEffectEnds(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	fallByEffect(t, r, e)
	if err := r.coreEndEffect(t, e, "Goblin", unconsciousC, playv1.EffectEndScope_EFFECT_END_SCOPE_THIS); err != nil {
		t.Fatalf("EndLastingEffect() error = %v", err)
	}
	if hasCondition(r.get(t, r.master), t, "Goblin", unconsciousC) {
		t.Fatal("the goblin is still unconscious")
	}
	r.wantProne(t, "Goblin", true)
}

// A character the master adds back while the combat is set up is the second road into a combat (a running one takes no player's
// character).
func TestACharacterAddedInSetupAtZeroIsProne(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newCave(t))
	e := r.start(t, plan{npcs: []*playv1.Participant{{CharacterId: r.goblin.GetId()}}, npcRolls: []int{1}, setup: true})
	if _, err := r.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: r.campaignID, EncounterId: e.GetId(), CombatantId: r.id(t, "Toren"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	r.correct(t, r.toren, hpIs(0))
	if _, err := r.master.combat.AddCombatants(t.Context(), connect.NewRequest(&playv1.AddCombatantsRequest{
		CampaignId: r.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(),
		Participants: []*playv1.Participant{{CharacterId: r.toren.GetId()}},
	})); err != nil {
		t.Fatalf("AddCombatants() error = %v", err)
	}
	r.wantProne(t, "Toren", true)
}

// A creature immune to Prone that a trap makes unconscious stays up.
func TestGuardACreatureImmuneToProneGetsNone(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	id := r.mustAddMonsters(t, e, func(q *playv1.AddMonstersRequest) {
		q.CreatureKey, q.Count, q.Hidden = "monster:black-pudding", 1, new(false)
	}).GetCombatantIds()[0]
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: unconsciousC}}}
	})
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{id} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	cs := r.get(t, r.master).GetCombatants()
	got := cs[slices.IndexFunc(cs, func(c *playv1.Combatant) bool { return c.GetId() == id })].GetConditions()
	if !slices.Equal(got, []string{unconsciousC}) {
		t.Errorf("the pudding's conditions = %v, want only %s", got, unconsciousC)
	}
}

func TestGuardACharacterAtZeroCannotStandUp(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.dropToren(t, e)
	e = r.passTo(t, e, "Toren")
	if _, err := r.standUp(t, r.caio, e, "Toren"); err == nil {
		t.Error("StandUp() at 0 hit points succeeded, want it refused")
	}
	r.wantProne(t, "Toren", true)
}

// The undo of each fall puts the whole combat back.
func TestUndoOfTheFallsPutsTheCombatBack(t *testing.T) {
	t.Parallel()
	t.Run("a blow", func(t *testing.T) {
		t.Parallel()
		r, e := newFallRig(t)
		r.correct(t, r.toren, hpIs(1))
		id := r.mustAttack(t, r.master, e, "Capitão Goblin", sword, "Toren", d20(19)).GetPendingDamage().GetId()
		r.mustDamage(t, r.master, e, id, typedDamage(5))
		newUndoWatch(t, r.armed).run(t, "the blow that drops Toren", nil, func() {
			if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
				t.Fatalf("apply the sword: %v", err)
			}
		})
	})
	t.Run("the master's Unconscious", func(t *testing.T) {
		t.Parallel()
		r, e := newFallRig(t)
		newUndoWatch(t, r.armed).run(t, "Unconscious by hand", nil, func() { fallByHand(t, r, e) })
	})
	t.Run("Sleep on two", func(t *testing.T) {
		t.Parallel()
		a := newCasters(t)
		e := a.castersFight(t, 1)
		a.stand(t, map[string][2]int32{"Pensantus": {1, 1}, "Toren": {1, 2}, "Brisa": {2, 1}})
		newUndoWatch(t, a).run(t, "Sleep", nil, func() {
			a.h.roller.queue(8, 8, 8, 8, 8)
			a.mustCast(t, a.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), a.at(t, "Capitão Goblin", "Goblin"), poolInApp)
			a.wantProne(t, "Goblin", true)
			a.wantProne(t, "Capitão Goblin", true)
		})
	})
}

// A trap fired before the combat, its damage settled while the combat runs, is no write of the combat and drops all the same.
func TestATrapDamageSettledFromOutsideTheCombatMakesTheCharacterProne(t *testing.T) {
	t.Parallel()
	r := newTrapRigOn(t, newCave(t))
	p := r.trap(t, "Poço", 14, 9, manualTrap, pit("2d6"))
	r.place(t, r.toren.GetId(), 14, 9)
	r.correct(t, r.toren, hpIs(1))
	if _, err := r.fireByHand(t, p, r.toren.GetId()); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	r.fallFight(t)
	r.wantProne(t, "Toren", false)
	r.applyOnlyTrapDamage(t, new(int32(5)))
	r.wantProne(t, "Toren", true)
}

// The wolf has 11 hit points: what a blow carries over to the druid decides whether she falls.
func TestABeastFormFallsOnlyWithTheDruid(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name       string
		own, taken int32
		prone      bool
	}{
		{"the damage carries her to 0", 1, 30, true},
		{"she keeps hit points of her own", 10, 12, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, e := formWolfFight(t, 0)
			s.correct(t, s.bri, hpIs(tt.own))
			s.strikeSalvia(t, e, tt.taken)
			if v := s.vitals(t, s.bri); v.GetWildShape() != nil || (v.GetHitPointsCurrent() == 0) != tt.prone {
				t.Fatalf("after %d damage: form %v, %d hit points", tt.taken, v.GetWildShape(), v.GetHitPointsCurrent())
			}
			s.wantProne(t, "Sálvia", tt.prone)
		})
	}
}

// Undoing the heal leaves Prone, and undoing the blow that dropped him takes it off. Brisa drops Toren herself, so that no turn
// ends between the blow and the heal.
func TestUndoOfAHealAndThenOfTheBlowTakesProneOff(t *testing.T) {
	t.Parallel()
	r, e := newFallRig(t)
	r.correct(t, r.toren, hpIs(1))
	e = r.passTo(t, e, "Brisa")
	r.h.roller.queue(1, 3)
	r.mustCast(t, r.bia, e, "Brisa", sacredFlame, nil, r.at(t, "Toren"), noCastRoll)
	id := r.firstPending(t)
	r.mustDamage(t, r.bia, e, id, inAppDamage)
	if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
		t.Fatalf("apply the flame: %v", err)
	}
	r.wantProne(t, "Toren", true)
	r.h.roller.queue(4)
	r.mustCast(t, r.bia, e, "Brisa", healingWord, slotOfLevel(1), r.at(t, "Toren"), noCastRoll)
	r.mustDamage(t, r.bia, e, r.firstPending(t), inAppDamage)
	for range 8 {
		if r.vitals(t, r.toren).GetHitPointsCurrent() == 1 {
			break
		}
		if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
			t.Fatalf("UndoLastAction() error = %v", err)
		}
		if r.vitals(t, r.toren).GetHitPointsCurrent() == 0 {
			r.wantProne(t, "Toren", true)
		}
	}
	if got := r.vitals(t, r.toren).GetHitPointsCurrent(); got != 1 {
		t.Fatalf("Toren has %d hit points after the undos, want 1", got)
	}
	r.wantProne(t, "Toren", false)
}
