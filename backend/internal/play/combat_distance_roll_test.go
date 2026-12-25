package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What each distance gives, in the list's at_distance and in the roll alike.

var (
	proneOnly = []string{"condition:prone"}
	// proneHeld is a prone target that is no longer a threat to a shooter beside it.
	proneHeld = []string{"condition:prone", "condition:incapacitated"}
	palsied   = []string{"condition:paralyzed"}
)

// wantRoll rolls the attack with the distance said and checks the roll.
func (a *armed) wantRoll(t *testing.T, u *user, e *playv1.Encounter, attacker, key, target string, d playv1.AttackDistance, want playv1.RollMode, critical bool, kinds ...playv1.AdvantageSourceKind) {
	t.Helper()
	a.h.roller.queue(8, 9)
	roll := a.mustAttack(t, u, e, attacker, key, target, far(d, inAppRoll)).GetRoll()
	wantKinds(t, "the roll from "+distanceName(d), roll.GetMode(), roll, want, critical, kinds...)
}

func TestDistance_WhatEachChoiceGives(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		attacker, key string
		conditions    []string
		master        bool
		distance      playv1.AttackDistance
		mode          playv1.RollMode
		critical      bool
		kinds         []playv1.AdvantageSourceKind
	}{
		"a bow from long range":            {attacker: "Toren", key: longbowKey, distance: farLong, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceLong}},
		"a thrown weapon from long range":  {attacker: "Toren", key: daggerKey, distance: farLong, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceLong}},
		"a bow from beside":                {attacker: "Toren", key: longbowKey, master: true, distance: farBeside, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceHostile}},
		"a bow at a prone target in reach": {attacker: "Toren", key: longbowKey, conditions: proneHeld, distance: farInReach, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceProne}},
		"a bow at a prone target beside":   {attacker: "Toren", key: longbowKey, conditions: proneHeld, master: true, distance: farBeside, mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourceProne}},
		"a glaive at a prone target in reach": {
			attacker: "Toren", key: glaiveKey, conditions: proneOnly, distance: farInReach, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
		"a glaive at a prone target beside": {
			attacker: "Toren", key: glaiveKey, conditions: proneOnly, master: true, distance: farBeside, mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
		"a dagger thrown at a prone target": {
			attacker: "Toren", key: daggerKey, conditions: proneHeld, distance: farInReach, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
		"a bow at a paralyzed target beside": {
			attacker: "Toren", key: longbowKey, conditions: palsied, master: true, distance: farBeside, mode: rolledAdvantage, critical: true, kinds: []playv1.AdvantageSourceKind{sourcePalsy},
		},
		"a dagger in melee at a paralyzed target": {
			attacker: "Toren", key: daggerKey, conditions: palsied, distance: farBeside, mode: rolledAdvantage, critical: true, kinds: []playv1.AdvantageSourceKind{sourcePalsy},
		},
		"a bow at a paralyzed target in reach": {
			attacker: "Toren", key: longbowKey, conditions: palsied, distance: farInReach, mode: rolledAdvantage, kinds: []playv1.AdvantageSourceKind{sourcePalsy},
		},
		"a cantrip at a prone target in reach": {
			attacker: "Pensantus", key: fireBolt, conditions: proneHeld, distance: farInReach, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceProne},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			if tc.conditions != nil {
				a.setConditions(t, e, "Goblin", tc.conditions...)
			}
			a.passTo(t, e, tc.attacker)
			u := a.who(tc.master, tc.attacker)
			tg := targetOf(a.mustOptions(t, u, e, tc.attacker), tc.key, "Goblin")
			wantAt(t, tg, tc.distance, tc.mode, tc.critical, tc.kinds...)
			a.wantRoll(t, u, e, tc.attacker, tc.key, "Goblin", tc.distance, tc.mode, tc.critical, tc.kinds...)
		})
	}
}

// BEYOND's entry has the long range's disadvantage for the master, and says
// nothing to a player, who cannot roll from there.
func TestDistance_TheEntryBeyondTheReach(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		master bool
		mode   playv1.RollMode
		kinds  []playv1.AdvantageSourceKind
	}{
		"the master": {master: true, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceLong}},
		"a player":   {mode: rolledNormal},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			tg := targetOf(a.mustOptions(t, a.who(tc.master, "Toren"), e, "Toren"), longbowKey, "Goblin")
			wantAt(t, tg, farBeyond, tc.mode, false, tc.kinds...)
		})
	}
}

// A thrown weapon from beside is in melee; in reach it is thrown, so a hostile
// creature beside the thrower counts against it.
func TestDistance_AThrownWeaponInMeleeAndThrown(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		distance playv1.AttackDistance
		mode     playv1.RollMode
		kinds    []playv1.AdvantageSourceKind
	}{
		"in melee": {distance: farBeside, mode: rolledNormal},
		"thrown":   {distance: farInReach, mode: rolledDisadvantage, kinds: []playv1.AdvantageSourceKind{sourceHostile}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newDistanceParty(t)
			e := a.theatreCasters(t, 1)
			a.passTo(t, e, "Toren")
			a.mustBeside(t, e, "Toren", "Goblin")
			tg := targetOf(a.mustOptions(t, a.master, e, "Toren"), daggerKey, "Capitão Goblin")
			wantAt(t, tg, tc.distance, tc.mode, false, tc.kinds...)
			a.wantRoll(t, a.master, e, "Toren", daggerKey, "Capitão Goblin", tc.distance, tc.mode, false, tc.kinds...)
		})
	}
}

// With nothing said: from beside for a marked pair, a melee attack of 5 ft and a
// thrown melee weapon, else in reach. The target's own mode is that distance's.
func TestDistance_TheDefaultWhenNothingIsSaid(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		attacker, key string
		beside        bool
		mode          playv1.RollMode
	}{
		"a melee weapon":          {attacker: "Toren", key: battleaxe, mode: rolledAdvantage},
		"a touch cantrip":         {attacker: "Pensantus", key: shockingGrasp, mode: rolledAdvantage},
		"a thrown weapon":         {attacker: "Toren", key: daggerKey, mode: rolledAdvantage},
		"a reach weapon":          {attacker: "Toren", key: glaiveKey, mode: rolledDisadvantage},
		"a bow":                   {attacker: "Toren", key: longbowKey, mode: rolledDisadvantage},
		"a ranged attack cantrip": {attacker: "Pensantus", key: fireBolt, mode: rolledDisadvantage},
		"a reach weapon, beside":  {attacker: "Toren", key: glaiveKey, beside: true, mode: rolledAdvantage},
		"a bow, beside":           {attacker: "Toren", key: longbowKey, beside: true, mode: rolledAdvantage},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.setConditions(t, e, "Goblin", proneHeld...)
			a.passTo(t, e, tc.attacker)
			if tc.beside {
				a.mustBeside(t, e, "Goblin", tc.attacker)
			}
			u := a.who(false, tc.attacker)
			tg := targetOf(a.mustOptions(t, u, e, tc.attacker), tc.key, "Goblin")
			wantKinds(t, "the target", tg.GetRollMode(), tg, tc.mode, false, sourceProne)
			a.wantRoll(t, u, e, tc.attacker, tc.key, "Goblin", farUnsaid, tc.mode, false, sourceProne)
		})
	}
}

// Only the master's choice takes apart two who are beside each other.
func TestDistance_APlayersFarChoiceOnATargetBesideIsFromBeside(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		key      string
		distance playv1.AttackDistance
	}{
		"a bow, in reach":      {key: longbowKey, distance: farInReach},
		"a bow, long":          {key: longbowKey, distance: farLong},
		"a thrown weapon, far": {key: daggerKey, distance: farLong},
		"a glaive, in reach":   {key: glaiveKey, distance: farInReach},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.setConditions(t, e, "Goblin", proneHeld...)
			a.mustBeside(t, e, "Goblin", "Toren")
			a.wantRoll(t, a.caio, e, "Toren", tc.key, "Goblin", tc.distance, rolledAdvantage, false, sourceProne)
		})
	}
}
