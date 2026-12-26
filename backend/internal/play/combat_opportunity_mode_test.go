package play

import (
	"slices"
	"strings"
	"testing"

	connect "connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

const (
	advantageMode    = playv1.RollMode_ROLL_MODE_ADVANTAGE
	disadvantageMode = playv1.RollMode_ROLL_MODE_DISADVANTAGE
	normalMode       = playv1.RollMode_ROLL_MODE_NORMAL
)

// modeOffer is one offer waiting: who answers it, with whom and on whom.
type modeOffer struct {
	a              *armed
	e              *playv1.Encounter
	u              *user
	reactor, mover string
	sources        int  // how many sources the answering reader is listed
	veiled         bool // the first of them rests on what the reader may not know
	appDice        bool // the roll is left to the app
}

// goblinOffer is Toren walked from 6,7 to 4,6, out of the reach of Goblin 1 at 7,8, which the master answers for.
func goblinOffer(t *testing.T, sources int, after func(c *cave, e *playv1.Encounter)) modeOffer {
	t.Helper()
	c := newCave(t)
	e := c.oppFight(t)
	c.leaveGoblin(t)
	after(c, e)
	return modeOffer{a: c.armed, e: e, u: c.master, reactor: "Goblin 1", mover: "Toren", sources: sources}
}

// monsterOffer is goblinOffer with a monster of the SRD at 7,7 as the reactor read.
func monsterOffer(t *testing.T, creature string, sources int, after func(c *cave, e *playv1.Encounter, label string)) modeOffer {
	t.Helper()
	c := newCave(t)
	e := c.oppFight(t)
	label := c.monsterNextTo(t, e, creature, [2]int32{7, 7})
	c.leaveGoblin(t)
	after(c, e, label)
	return modeOffer{a: c.armed, e: e, u: c.master, reactor: label, mover: "Toren", sources: sources}
}

// theatreOffer is a goblin said to leave Toren's reach in a combat without a map, which Toren's player answers.
func theatreOffer(t *testing.T, sources int, beside bool) modeOffer {
	t.Helper()
	a := newArmed(t)
	return theatreLeaves(t, a, sources, beside)
}

// theatreLeaves is the offer of theatreOffer in the combat of a's party.
func theatreLeaves(t *testing.T, a *armed, sources int, beside bool) modeOffer {
	t.Helper()
	e := a.theatreThree(t)
	if beside {
		a.mustBeside(t, e, "Toren", "Goblin")
	}
	a.passTo(t, e, "Goblin")
	a.mustOffer(t, e, "Goblin", "Toren")
	a.setConditions(t, e, "Goblin", proneKey)
	return modeOffer{a: a, e: e, u: a.caio, reactor: "Toren", mover: "Goblin", sources: sources}
}

// recklessOffer is a barbarian who took Reckless Attack on his turn, provoked there by the goblin's readied move: an
// opportunity attack is no attack of his turn, so Reckless Attack gives it nothing.
func recklessOffer(t *testing.T) modeOffer {
	t.Helper()
	a, e := brutalFight(t, 2)
	e = a.passTo(t, e, "Goblin")
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_MOVE,
	})
	e = a.passTo(t, a.mustEndTurn(t, a.master, e), "Ragna")
	if _, err := a.caio.combat.TakeAction(t.Context(), connect.NewRequest(&playv1.TakeActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Ragna"), ActionKey: "feature:reckless-attack", IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("Reckless Attack error = %v", err)
	}
	a.mustFire(t, e, "Goblin")
	release := func(r *playv1.MoveCombatantRequest) { r.ReleaseReadied = true }
	if _, err := a.frozenMove(t, a.master, "Goblin", 7, 3, release); err != nil {
		t.Fatalf("the goblin's readied move: %v", err)
	}
	return modeOffer{a: a, e: e, u: a.caio, reactor: "Ragna", mover: "Goblin"}
}

// squeezedOffer is a goblin of two squares that left Toren's reach from a square where a wall of the cave holds part of
// it, and stands whole where it is now.
func squeezedOffer(t *testing.T) modeOffer {
	t.Helper()
	c := newCave(t)
	e := c.oppFight(t)
	c.passTo(t, c.get(t, c.master), "Goblin 1")
	c.moveOffering(t, "Goblin 1", 5, 9)
	c.execSQL(t, `UPDATE combatants SET size = 'large' WHERE id = $1`, c.id(t, "Goblin 1"))
	return modeOffer{a: c.armed, e: e, u: c.caio, reactor: "Toren", mover: "Goblin 1", sources: 1}
}

// TestOpportunityOfferSaysTheModeTheRollTakes: each attack of an offer says the mode and the sources of its roll
// (SRD 5.1, advantage and disadvantage), and the roll with that many typed d20 is taken with the same ones.
func TestOpportunityOfferSaysTheModeTheRollTakes(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name  string
		build func(t *testing.T) modeOffer
		want  playv1.RollMode
	}{
		{"plain", func(t *testing.T) modeOffer {
			t.Helper()
			return goblinOffer(t, 0, func(*cave, *playv1.Encounter) {})
		}, normalMode},
		{"a prone mover, beside the square it left", func(t *testing.T) modeOffer {
			t.Helper()
			return goblinOffer(t, 1, func(c *cave, e *playv1.Encounter) { c.setConditions(t, e, "Toren", proneKey) })
		}, advantageMode},
		{"a blinded reactor", func(t *testing.T) modeOffer {
			t.Helper()
			// An ooze keeps the offer blinded: its blindsight still senses the mover.
			return monsterOffer(t, "monster:gray-ooze", 1, func(c *cave, e *playv1.Encounter, ooze string) {
				c.setConditions(t, e, ooze, "condition:blinded")
			})
		}, disadvantageMode},
		{"a prone mover and a poisoned reactor", func(t *testing.T) modeOffer {
			t.Helper()
			return goblinOffer(t, 2, func(c *cave, e *playv1.Encounter) {
				c.setConditions(t, e, "Toren", proneKey)
				c.setConditions(t, e, "Goblin 1", "condition:poisoned")
			})
		}, normalMode},
		{"a mover that ended far", func(t *testing.T) modeOffer {
			t.Helper()
			return goblinOffer(t, 1, func(c *cave, e *playv1.Encounter) {
				c.setConditions(t, e, "Toren", proneKey)
				c.mustMove(t, c.master, "Toren", 3, 6)
			})
		}, advantageMode},
		{"an ally beside the square it left", func(t *testing.T) modeOffer {
			t.Helper()
			return monsterOffer(t, "monster:wolf", 1, func(*cave, *playv1.Encounter, string) {})
		}, advantageMode},
		{"a weapon that can be thrown", func(t *testing.T) modeOffer {
			t.Helper()
			return monsterOffer(t, "monster:guard", 1, func(c *cave, e *playv1.Encounter, _ string) {
				c.setConditions(t, e, "Toren", proneKey)
			})
		}, advantageMode},
		{"a mounted mover", func(t *testing.T) modeOffer {
			t.Helper()
			c, _ := mountLeaves(t)
			e := c.get(t, c.master)
			c.setConditions(t, e, "Ogro", proneKey)
			return modeOffer{a: c.armed, e: e, u: c.master, reactor: "Goblin 1", mover: "Ogro", sources: 1}
		}, advantageMode},
		{"offered by hand", func(t *testing.T) modeOffer {
			t.Helper()
			c := newCave(t)
			e := c.oppFight(t)
			c.mustOffer(t, e, "Toren", "Goblin 1")
			c.setConditions(t, e, "Toren", proneKey)
			return modeOffer{a: c.armed, e: e, u: c.master, reactor: "Goblin 1", mover: "Toren", sources: 1}
		}, advantageMode},
		{"without a map, beside", func(t *testing.T) modeOffer {
			t.Helper()
			return theatreOffer(t, 1, true)
		}, advantageMode},
		{"without a map, not beside", func(t *testing.T) modeOffer {
			t.Helper()
			return theatreOffer(t, 1, false)
		}, advantageMode},
		{"without a map, a reach weapon not beside", func(t *testing.T) modeOffer {
			t.Helper()
			a := newArmedWith(t, func(a *armed) {
				a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{"equipment:glaive"}, nil)
				a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
				a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
			})
			return theatreLeaves(t, a, 1, false)
		}, disadvantageMode},
		{"a reckless barbarian on his own turn", recklessOffer, normalMode},
		{"a thrown weapon, offered by hand, the mover far away", func(t *testing.T) modeOffer {
			t.Helper()
			c := newCave(t)
			e := c.oppFight(t)
			guard := c.monsterNextTo(t, e, "monster:guard", [2]int32{7, 7})
			c.mustOffer(t, e, "Toren", guard)
			c.mustMove(t, c.master, "Toren", 1, 6)
			return modeOffer{a: c.armed, e: e, u: c.master, reactor: guard, mover: "Toren"}
		}, normalMode},
		{"a mover squeezed on the square it left", squeezedOffer, advantageMode},
		{"with the app's dice", func(t *testing.T) modeOffer {
			t.Helper()
			o := goblinOffer(t, 1, func(c *cave, e *playv1.Encounter) { c.setConditions(t, e, "Toren", proneKey) })
			o.appDice = true
			return o
		}, advantageMode},
		{"a player's reactor with both, one die", func(t *testing.T) modeOffer {
			t.Helper()
			o := theatreOffer(t, 2, true)
			o.a.setConditions(t, o.e, "Toren", "condition:poisoned")
			return o
		}, normalMode},
		{"a source the reactor's player does not see", func(t *testing.T) modeOffer {
			t.Helper()
			a := newMarkCasters(t, &tableMod{
				Kind: rulesv1.TableEffectModifierKind_TABLE_EFFECT_MODIFIER_KIND_ATTACK_DISADVANTAGE,
			})
			e := a.markOn(t, "Toren")
			hideEffect(t, a, e, "Toren")
			a.passTo(t, e, "Goblin")
			a.mustOffer(t, e, "Goblin", "Toren")
			return modeOffer{a: a, e: e, u: a.caio, reactor: "Toren", mover: "Goblin", sources: 1, veiled: true}
		}, disadvantageMode},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tt.build(t).check(t, tt.want)
		})
	}
}

// check reads the offer's first attack as who answers, then rolls it with the typed d20 its mode takes.
func (o modeOffer) check(t *testing.T, want playv1.RollMode) {
	t.Helper()
	offers := o.a.get(t, o.u).GetOpportunityOffers()
	i := slices.IndexFunc(offers, func(f *playv1.OpportunityOffer) bool { return f.GetReactorId() == o.a.id(t, o.reactor) })
	if i < 0 || len(offers[i].GetAttacks()) == 0 {
		t.Fatalf("the offers = %v, want %s's with an attack", offers, o.reactor)
	}
	said := offers[i].GetAttacks()[0]
	if said.GetRollMode() != want || len(said.GetSources()) != o.sources {
		t.Fatalf("the offer's attack = mode %v, sources %v; want %v with %d", said.GetRollMode(), said.GetSources(), want, o.sources)
	}
	if o.veiled && !strings.HasPrefix(said.GetSources()[0].GetTextPt(), "Outra fonte") {
		t.Errorf("the reactor's player reads %v, want the hidden source as \"Outra fonte\"", said.GetSources())
	}
	faces := []int32{12}
	if want != normalMode {
		faces = []int32{12, 7}
	}
	res, err := o.a.attackAs(t, o.u, o.e, o.reactor, said.GetKey(), o.mover, func(r *playv1.RollAttackRequest) {
		r.OpportunityOfferId, r.D20Faces = offers[i].GetId(), faces
		if o.appDice {
			r.D20Faces, r.Roll = nil, &playv1.RollAttackRequest_RollInApp{RollInApp: true}
		}
	}, false)
	if err != nil {
		t.Fatalf("the offer's attack with %d d20 error = %v", len(faces), err)
	}
	rolled := res.GetRoll()
	same := slices.EqualFunc(rolled.GetSources(), said.GetSources(), func(x, y *playv1.AdvantageSource) bool { return proto.Equal(x, y) })
	if rolled.GetMode() != want || !same {
		t.Errorf("the roll = mode %v, sources %v; the offer said %v, %v", rolled.GetMode(), rolled.GetSources(), want, said.GetSources())
	}
}
