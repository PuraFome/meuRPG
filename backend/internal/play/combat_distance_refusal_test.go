package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What a distance is refused for, and that a refusal rolls, spends and writes
// nothing.

// nothingDone checks that the call wrote no event, rolled no die and left the action.
func (a *armed) nothingDone(t *testing.T, label string, call func()) {
	t.Helper()
	events, dice := a.events(t), a.h.roller.taken()
	call()
	if got := a.events(t); got != events {
		t.Errorf("events = %d after the refusal, want %d", got, events)
	}
	if got := a.h.roller.taken(); got != dice {
		t.Errorf("%d dice rolled by a refused call", got-dice)
	}
	if byLabel(t, a.get(t, a.master), label).GetActionUsed() {
		t.Errorf("%s's action is spent by a refused call", label)
	}
}

func castFar(t *testing.T, a *armed, d playv1.AttackDistance, label string) []*playv1.SpellTarget {
	t.Helper()
	return []*playv1.SpellTarget{{CombatantId: a.id(t, label), Distance: d}}
}

func castInApp(r *playv1.CastSpellRequest) {
	r.Roll = &playv1.CastSpellRequest_RollInApp{RollInApp: true}
}

func TestDistance_APlayerIsRefusedBeyondTheReach(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		caster string
		call   func(t *testing.T, a *armed, e *playv1.Encounter) error
	}{
		"a bow": {caster: "Toren", call: func(t *testing.T, a *armed, e *playv1.Encounter) error {
			t.Helper()
			_, err := a.attack(t, a.caio, e, "Toren", longbowKey, "Goblin", far(farBeyond, inAppRoll))
			return err
		}},
		"a reach weapon": {caster: "Toren", call: func(t *testing.T, a *armed, e *playv1.Encounter) error {
			t.Helper()
			_, err := a.attack(t, a.caio, e, "Toren", glaiveKey, "Goblin", far(farBeyond, inAppRoll))
			return err
		}},
		"an attack cantrip": {caster: "Pensantus", call: func(t *testing.T, a *armed, e *playv1.Encounter) error {
			t.Helper()
			_, err := a.attack(t, a.ana, e, "Pensantus", fireBolt, "Goblin", far(farBeyond, inAppRoll))
			return err
		}},
		"a spell": {caster: "Brisa", call: func(t *testing.T, a *armed, e *playv1.Encounter) error {
			t.Helper()
			_, err := a.cast(t, a.bia, e, "Brisa", guidingBolt, slotOfLevel(1), castFar(t, a, farBeyond, "Goblin"), castInApp)
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.caster)
			a.nothingDone(t, tc.caster, func() {
				b := wantBlockedBy(t, "from beyond the reach", tc.call(t, a, e), blockedOutOfReach)
				if b.GetMissingFt() != 0 {
					t.Errorf("missing_ft = %d, want none", b.GetMissingFt())
				}
			})
		})
	}
}

// The master is warned, with the rule of a weapon or of a spell and no feet, and
// confirmed the attack rolls as past the long range on a map.
func TestDistance_TheMasterIsWarnedBeyondTheReach(t *testing.T) {
	t.Parallel()
	attack := func(attacker, key string) func(*testing.T, *armed, *playv1.Encounter, ...playv1.MasterRule) (*playv1.AttackRoll, error) {
		return func(t *testing.T, a *armed, e *playv1.Encounter, rules ...playv1.MasterRule) (*playv1.AttackRoll, error) {
			t.Helper()
			res, err := a.attack(t, a.master, e, attacker, key, "Goblin", confirmingAttack(far(farBeyond, inAppRoll), rules))
			return res.GetRoll(), err
		}
	}
	for name, tc := range map[string]struct {
		caster string
		rule   playv1.MasterRule
		roll   func(*testing.T, *armed, *playv1.Encounter, ...playv1.MasterRule) (*playv1.AttackRoll, error)
	}{
		"a bow":             {caster: "Toren", rule: ruleReach, roll: attack("Toren", longbowKey)},
		"an attack cantrip": {caster: "Pensantus", rule: ruleSpellRange, roll: attack("Pensantus", fireBolt)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.caster)
			a.nothingDone(t, tc.caster, func() {
				_, err := tc.roll(t, a, e)
				wantMasterWarned(t, "from beyond the reach", err, brk(tc.rule, 0, a.id(t, "Goblin")))
			})
			a.h.roller.queue(8, 9)
			roll, err := tc.roll(t, a, e, tc.rule)
			if err != nil {
				t.Fatalf("confirmed: %v", err)
			}
			wantKinds(t, "the confirmed roll", roll.GetMode(), roll, rolledDisadvantage, false, sourceLong)
			if got := len(roll.GetD20().GetFaces()); got != 2 {
				t.Errorf("d20 rolled = %d, want 2", got)
			}
		})
	}
}

func TestDistance_TheMasterIsWarnedForASpellBeyondTheRange(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.passTo(t, e, "Brisa")
	cast := func(rules ...playv1.MasterRule) (*playv1.CastSpellResponse, error) {
		return a.cast(t, a.master, e, "Brisa", guidingBolt, slotOfLevel(1), castFar(t, a, farBeyond, "Goblin"), confirmingCast(castInApp, rules))
	}
	a.nothingDone(t, "Brisa", func() {
		_, err := cast()
		wantMasterWarned(t, "a spell from beyond the range", err, brk(ruleSpellRange, 0, a.id(t, "Goblin")))
	})
	a.h.roller.queue(8, 9)
	res, err := cast(ruleSpellRange)
	if err != nil {
		t.Fatalf("confirmed: %v", err)
	}
	tg := res.GetCast().GetTargets()[0]
	if got := len(tg.GetAttackRoll().GetFaces()); tg.GetAttackMode() != rolledDisadvantage || got != 2 {
		t.Errorf("the confirmed ray: mode %v with %d d20, want disadvantage with 2", tg.GetAttackMode(), got)
	}
	if s := tg.GetAttackSources(); len(s) != 1 || s[0].GetKind() != sourceLong {
		t.Errorf("the confirmed ray's sources = %v, want long range", s)
	}
}

func TestDistance_WhatIsRefused(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		attacker, key string
		master        bool
		distance      playv1.AttackDistance
		code          connect.Code
	}{
		"beside, said by a player of a bow on an unmarked target":    {attacker: "Toren", key: longbowKey, distance: farBeside, code: connect.CodePermissionDenied},
		"beside, said by a player of a glaive on an unmarked target": {attacker: "Toren", key: glaiveKey, distance: farBeside, code: connect.CodePermissionDenied},
		"beside, said by a player of a cantrip":                      {attacker: "Pensantus", key: fireBolt, distance: farBeside, code: connect.CodePermissionDenied},
		"long, with no long range":                                   {attacker: "Pensantus", key: fireBolt, master: true, distance: farLong, code: connect.CodeInvalidArgument},
		"long, with a glaive":                                        {attacker: "Toren", key: glaiveKey, master: true, distance: farLong, code: connect.CodeInvalidArgument},
		"in reach, with a melee weapon of 5 ft":                      {attacker: "Toren", key: battleaxe, distance: farInReach, code: connect.CodeInvalidArgument},
		"in reach, with a touch cantrip":                             {attacker: "Pensantus", key: shockingGrasp, master: true, distance: farInReach, code: connect.CodeInvalidArgument},
		"long, with a melee weapon of 5 ft":                          {attacker: "Toren", key: battleaxe, master: true, distance: farLong, code: connect.CodeInvalidArgument},
		"a number that is not a distance":                            {attacker: "Toren", key: longbowKey, master: true, distance: playv1.AttackDistance(99), code: connect.CodeInvalidArgument},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.attacker)
			a.nothingDone(t, tc.attacker, func() {
				_, err := a.attack(t, a.who(tc.master, tc.attacker), e, tc.attacker, tc.key, "Goblin", far(tc.distance, inAppRoll))
				wantCode(t, "RollAttack", err, tc.code)
			})
		})
	}
}

func TestDistance_OnAMapNoneIsTaken(t *testing.T) {
	t.Parallel()
	a := newDistanceParty(t)
	e := a.threeAndAGoblin(t)
	a.nothingDone(t, "Toren", func() {
		_, err := a.attack(t, a.master, e, "Toren", longbowKey, "Goblin", far(farInReach, inAppRoll))
		wantCode(t, "a distance on a map", err, connect.CodeInvalidArgument)
	})
}

func TestDistance_OpportunityAndReactionAttacksTakeNone(t *testing.T) {
	t.Parallel()
	a, e := distanceFight(t)
	a.nothingDone(t, "Toren", func() {
		_, err := a.attackAs(t, a.master, e, "Goblin", sword, "Pensantus", far(farBeside, inAppRoll), true)
		wantCode(t, "a reaction by hand", err, connect.CodeInvalidArgument)
	})
	a.passTo(t, e, "Goblin")
	offer := a.mustOffer(t, e, "Goblin", "Toren").GetOpportunityOfferId()
	_, err := a.attackWithOffer(t, a.caio, e, "Toren", battleaxe, "Goblin", offer, far(farBeside, inAppRoll))
	wantCode(t, "an opportunity attack", err, connect.CodeInvalidArgument)
}

// A spell with no attack roll takes no distance: its mark is beyond_reach.
func TestDistance_ASpellWithNoAttackRollTakesNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		caster, spell string
		slot          *playv1.SpellSlot
	}{
		"a save cantrip": {caster: "Brisa", spell: sacredFlame},
		"darts":          {caster: "Pensantus", spell: magicMissileSpell, slot: slotOfLevel(1)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.passTo(t, e, tc.caster)
			a.nothingDone(t, tc.caster, func() {
				targets := castFar(t, a, farInReach, "Goblin")
				if tc.spell == magicMissileSpell {
					targets[0].Darts = 3
				}
				_, err := a.cast(t, a.master, e, tc.caster, tc.spell, tc.slot, targets, noCastRoll)
				wantCode(t, "CastSpell", err, connect.CodeInvalidArgument)
			})
		})
	}
}
