package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
)

// Being incapacitated ends the concentration, whatever gave the condition (SRD 5.1,
// "Duration", Concentration). These tests need the database.

// newIncapRig is the cave with traps, where Brisa (cleric) prepared Bless and Pensantus knows
// Sleep; Brisa is on turn and concentrates on Bless on Toren and Pensantus.
func newIncapRig(t *testing.T) (*trapRig, *playv1.Encounter) {
	t.Helper()
	r := newTrapRigOn(t, newCaveFrom(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			abilities(10, 14, 12, 10, 8), nil, []string{fireBolt}, []string{sleepSpell}, []string{sleepSpell})
		a.bri = a.bia.castingHero(t, a.campaignID, "Brisa", classLevel("class:cleric", 3, "subclass:life"),
			abilities(10, 16, 14, 16, 8), []string{sacredFlame}, nil, []string{blessKey}, "")
	}))
	e := r.passTo(t, r.fight(t), "Brisa")
	r.mustCast(t, r.bia, e, "Brisa", blessKey, slotOfLevel(1), r.at(t, "Toren", "Pensantus"), noCastRoll)
	if !r.blessHeld(t) {
		t.Fatal("Brisa does not concentrate on Bless after casting it")
	}
	return r, e
}

// blessHeld says whether Brisa concentrates on Bless and Toren has its effect.
func (r *trapRig) blessHeld(t *testing.T) bool {
	t.Helper()
	view := r.get(t, r.master)
	return byLabel(t, view, "Brisa").GetConcentrationSpell() == blessKey && cardOf(t, byLabel(t, view, "Toren"), blessKey) != nil
}

// incapRoute gives Brisa an incapacitating condition; col is where an attacker stands next to her.
type incapRoute struct {
	name, condition string
	col             int32
	apply           func(t *testing.T, r *trapRig, e *playv1.Encounter)
}

func incapByHand(condition string) incapRoute {
	return incapRoute{name: "the master's " + condition, condition: condition, col: 5, apply: func(t *testing.T, r *trapRig, e *playv1.Encounter) {
		t.Helper()
		r.setConditions(t, e, "Brisa", condition)
	}}
}

func incapByTrap(t *testing.T, r *trapRig, _ *playv1.Encounter) {
	t.Helper()
	p := r.trap(t, "Gás", 20, 12, manualTrap, func(s *mapsv1.TrapSpec) {
		s.Effect = &rulesv1.TrapEffect{Conditions: []*rulesv1.TrapCondition{{ConditionKey: "condition:paralyzed"}}}
	})
	brisa := r.id(t, "Brisa")
	if _, err := r.fireRaw(t, p, func(q *playv1.FireTrapRequest) { q.TargetIds = []string{brisa} }); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
}

func incapBySleep(t *testing.T, r *trapRig, e *playv1.Encounter) {
	t.Helper()
	r.mustMove(t, r.master, "Brisa", 12, 7) // alone, so the sphere reaches nobody else
	e = r.passTo(t, e, "Pensantus")
	r.h.roller.queue(8, 8, 8, 8, 8)
	r.mustCast(t, r.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), r.at(t, "Brisa"), poolInApp)
}

// incapByGhoul has a ghoul claw Brisa, who fails the save against the paralysis.
func incapByGhoul(t *testing.T, r *trapRig, e *playv1.Encounter) {
	t.Helper()
	r.h.roller.queue(1)
	added := r.mustAddMonsters(t, e, func(q *playv1.AddMonstersRequest) {
		q.CreatureKey, q.Count, q.Hidden = "monster:ghoul", 1, new(false)
	})
	ghoul := byLabelID(t, r.get(t, r.master), added.GetCombatantIds()[0])
	r.put(t, ghoul, 3, 7)
	e = r.passTo(t, e, ghoul)
	res := r.mustAttack(t, r.master, e, ghoul, "basic:1", "Brisa", d20(19))
	id := res.GetPendingDamage().GetId()
	r.mustDamage(t, r.master, e, id, typedDamage(5))
	if _, err := r.armed.settle(t, r.master, e, id, true); err != nil {
		t.Fatalf("apply the claws: %v", err)
	}
	r.keepAllConcentrations(t, e) // the claws' damage asks a save, kept
	offers := ridersOfKind(r.get(t, r.master), playv1.HitRiderKind_HIT_RIDER_KIND_CREATURE)
	if len(offers) != 1 {
		t.Fatalf("creature offers = %v, want the claws' paralysis", offers)
	}
	r.h.roller.queue(1)
	if _, err := r.useRider(t, r.master, e, offers[0].GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_APPLY); err != nil {
		t.Fatalf("UseHitRider(apply) error = %v", err)
	}
}

const ghoulRoute = "a ghoul's claws"

func incapRoutes() []incapRoute {
	var out []incapRoute
	for _, c := range incapacitatingConditions {
		out = append(out, incapByHand(c))
	}
	return append(out,
		incapRoute{name: "a trap", condition: "condition:paralyzed", col: 5, apply: incapByTrap},
		incapRoute{name: "Sleep", condition: "condition:unconscious", col: 11, apply: incapBySleep},
		incapRoute{name: ghoulRoute, condition: "condition:paralyzed", col: 5, apply: incapByGhoul},
	)
}

// wantBlessEnded applies the route and checks the concentration and Bless are gone.
func wantBlessEnded(t *testing.T, r *trapRig, e *playv1.Encounter, route incapRoute) {
	t.Helper()
	route.apply(t, r, e)
	view := r.get(t, r.master)
	if !hasCondition(view, t, "Brisa", route.condition) {
		t.Fatalf("Brisa's conditions = %v, want %s", byLabel(t, view, "Brisa").GetConditions(), route.condition)
	}
	if got := byLabel(t, view, "Brisa").GetConcentrationSpell(); got != "" {
		t.Errorf("incapacitated, Brisa still concentrates on %q, want none", got)
	}
	if cardOf(t, byLabel(t, view, "Toren"), blessKey) != nil {
		t.Error("Toren still has Bless after its caster was incapacitated, want it gone")
	}
}

func TestIncapacitatedByAnyRouteEndsTheConcentration(t *testing.T) {
	t.Parallel()
	for _, route := range incapRoutes() {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			r, e := newIncapRig(t)
			wantBlessEnded(t, r, e, route)
			r.put(t, "Capitão Goblin", route.col, 7)
			r.strikeBrisa(t, e, "Capitão Goblin")
			if r.windowOf(t, r.bia, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) != nil {
				t.Error("10 damage asks Brisa for a concentration save, want none: the concentration ended")
			}
		})
	}
}

// The claws are not here: a rider used on a hit cannot be undone.
func TestUndoOfAnIncapacitatingConditionBringsTheConcentrationBack(t *testing.T) {
	t.Parallel()
	routes := slices.DeleteFunc(incapRoutes(), func(r incapRoute) bool { return r.name == ghoulRoute })
	for _, route := range routes {
		t.Run(route.name, func(t *testing.T) {
			t.Parallel()
			r, e := newIncapRig(t)
			wantBlessEnded(t, r, e, route)
			if err := r.undo(t, r.master, e, lastUndoable(t, r.armed)); err != nil {
				t.Fatalf("UndoLastAction() error = %v", err)
			}
			if !r.blessHeld(t) || hasCondition(r.get(t, r.master), t, "Brisa", route.condition) {
				t.Error("after the undo want Brisa concentrating on Bless, Toren blessed and no condition")
			}
		})
	}
}

func TestAConditionThatDoesNotIncapacitateKeepsTheConcentration(t *testing.T) {
	t.Parallel()
	for _, condition := range []string{"condition:prone", "condition:poisoned"} {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			r, e := newIncapRig(t)
			r.setConditions(t, e, "Brisa", condition)
			if !r.blessHeld(t) {
				t.Errorf("%s ended Bless, want the concentration kept", condition)
			}
			r.put(t, "Capitão Goblin", 5, 7)
			r.strikeBrisa(t, e, "Capitão Goblin")
			if r.windowOf(t, r.bia, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
				t.Errorf("%s: damage asks no concentration save, want one", condition)
			}
		})
	}
}

func TestAnIncapacitatingEffectOutsideACombatClosesTheCast(t *testing.T) {
	t.Parallel()
	for _, condition := range slices.Clone(incapacitatingConditions) {
		t.Run(condition, func(t *testing.T) {
			t.Parallel()
			a := newBlessParty(t)
			a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens})
			if _, err := a.master.lasting.AddCharacterEffect(t.Context(), connect.NewRequest(&playv1.AddCharacterEffectRequest{
				CampaignId: a.campaignID, CharacterIds: []string{a.bri.GetId()}, CatalogKey: condition, IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("AddCharacterEffect(%s) error = %v", condition, err)
			}
			for _, c := range a.casts(t, a.master).GetActive() {
				if c.GetSpellKey() == blessKey {
					t.Errorf("%s: the Bless cast is still active, want it closed", condition)
				}
			}
			a.wantBlessRows(t, condition, 0)
		})
	}
}
