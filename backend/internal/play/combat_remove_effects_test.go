package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// What the combatant the master removes put on the others is freed or ended, and its areas let go (#1662, RN-22, RN-37).

const (
	untilEnd  = playv1.EffectDurationKind_EFFECT_DURATION_KIND_UNTIL_END_OF_TURN_OF
	stunnedOn = "condition:stunned"
)

// untilTurnEnd is a duration that ends with the next turn of the label, held by the concentration of caster when named.
func (a *armed) untilTurnEnd(t *testing.T, label, caster string) func(*playv1.AddLastingEffectRequest) {
	t.Helper()
	return func(r *playv1.AddLastingEffectRequest) {
		r.Duration = &playv1.EffectDurationChoice{Kind: untilEnd, AnchorCombatantId: a.id(t, label)}
		if caster != "" {
			r.CasterId, r.Concentration = a.id(t, caster), new(true)
		}
	}
}

func TestRemoveCasterTheAcidStillLandsOnItsTargetsTurn(t *testing.T) {
	t.Parallel()
	a, ogre := newAcidWizards(t)
	e := a.acidFight(t, ogre)
	cast := a.arrow(t, e, acidArrowSlot, acidArrowHitFace)
	a.h.roller.queue(4, 4, 4, 4)
	a.mustDamage(t, a.ana, e, cast.GetCast().GetPendingDamages()[0].GetId(), inAppDamage)
	e = a.mustRemove(t, e, "Pensantus")
	e = a.passTo(t, e, "Ogre")
	a.h.roller.queue(3, 4)
	a.mustEndTurn(t, a.master, e)
	if cur, _, _ := a.hp(t, "Ogre"); cur != 37 {
		t.Errorf("the ogre's hit points after its turn = %d, want 37 (44 - 7)", cur)
	}
	if card := a.ogreArrow(t); card != nil {
		t.Errorf("the card after the ogre's turn = %v, want it gone", card)
	}
}

func TestRemoveCasterWhatLastsUntilItsTurnEndsAtOnce(t *testing.T) {
	t.Parallel()
	t.Run("a Ray of Frost", func(t *testing.T) {
		t.Parallel()
		a, e := beamFight(t)
		const target = "Capitão Goblin"
		speed := a.speedOf(t, target)
		hit := a.mustAttack(t, a.ana, e, "Pensantus", rayOfFrost, target, d20(15)).GetPendingDamage()
		if _, err := a.settle(t, a.master, e, hit.GetId(), false); err != nil {
			t.Fatalf("DiscardPendingDamage() error = %v", err)
		}
		a.wantSlowed(t, e, "before the removal", target, 1, speed-10)
		a.mustRemove(t, e, "Pensantus")
		a.wantSlowed(t, e, "after the removal", target, 0, speed)
	})
	t.Run("a Stunning Strike", func(t *testing.T) {
		t.Parallel()
		a := newArmedWith(t, func(a *armed) {
			a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:monk", 5, ""), abilities(10, 16, 14, 14, 8), nil, nil, nil)
			a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 8), nil, []string{fireBolt})
			a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
		})
		e := a.threeAndAGoblin(t)
		speed := a.speedOf(t, "Goblin")
		hit := a.mustAttack(t, a.caio, e, "Toren", unarmed, "Goblin", d20(15)).GetPendingDamage()
		a.h.roller.queue(1) // the goblin fails
		offer := ridersOfKind(a.get(t, a.caio), playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE)[0]
		if _, err := a.useRider(t, a.caio, e, offer.GetId(), playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN); err != nil {
			t.Fatalf("UseHitRider(stun) error = %v", err)
		}
		if _, err := a.settle(t, a.master, e, hit.GetId(), false); err != nil {
			t.Fatalf("DiscardPendingDamage() error = %v", err)
		}
		if !hasCondition(a.get(t, a.master), t, "Goblin", stunnedOn) {
			t.Fatal("the goblin is not stunned: the test proves nothing")
		}
		after := a.mustRemove(t, e, "Toren")
		goblin := byLabel(t, after, "Goblin")
		if slices.Contains(goblin.GetConditions(), stunnedOn) || len(goblin.GetEffects()) != 0 || a.speedOf(t, "Goblin") != speed {
			t.Errorf("the goblin keeps conditions %v, effects %v, speed %d (was %d)", goblin.GetConditions(), goblin.GetEffects(), a.speedOf(t, "Goblin"), speed)
		}
	})
}

func TestRemoveCasterAConcentrationPutInTwoGoesOnAndEndsTogether(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.heldByHand(t, e, "spell:hold-person", "Toren", "Brisa")
	a.heldByHand(t, e, "spell:hold-person", "Pensantus", "Brisa")
	e = a.mustRemove(t, e, "Brisa")
	for _, who := range []string{"Toren", "Pensantus"} {
		if cardOf(t, byLabel(t, e, who), "spell:hold-person") == nil {
			t.Fatalf("%s lost the effect with its caster", who)
		}
	}
	cast := a.oneActive(t, a.master, "spell:hold-person")
	if _, err := a.endSpell(t, a.bia, cast.GetId()); err != nil {
		t.Fatalf("EndActiveSpell() error = %v", err)
	}
	a.wantUntouched(t, "Toren")
	a.wantUntouched(t, "Pensantus")
}

func TestRemoveCasterTheClockWinsOverItsConcentration(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustAddEffect(t, e, "spell:hold-person", []string{"Toren"}, a.untilTurnEnd(t, "Brisa", "Brisa"))
	a.mustRemove(t, e, "Brisa")
	a.wantUntouched(t, "Toren")
}

func TestRemoveCasterItsWebLetsGoOfEverybody(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Toren", 20, 8)
	if c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("Toren's player is asked no save: the test proves nothing")
	}
	c.mustRemove(t, e, "Pensantus")
	c.wantWebbed(t, "Goblin", false)
	c.wantWebbed(t, "Toren", false)
	if w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("the save of a web that is gone is still asked: %v", w)
	}
	if n := c.zonesOf(t, webSpell); n != 0 {
		t.Errorf("webs = %d, want none", n)
	}
	c.oneActive(t, c.ana, webSpell)
}

// The leaver caught in its own web goes home free of it.
func TestRemoveCasterCaughtInItsOwnWebGoesHomeFree(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Pensantus", 20, 8)
	w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Pensantus is asked no save: the test proves nothing")
	}
	if _, err := c.rollEffectSave(t, c.ana, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	c.wantWebbed(t, "Pensantus", true)
	c.mustRemove(t, e, "Pensantus")
	c.wantRowsHeld(t, "after the removal", c.pens.GetId(), webHold, 0)
}

func TestRemoveCasterItsEntangleLetsGo(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	c.entangleFight(t)
	c.h.roller.queue(5)
	c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(18, 3), nil)
	ogre := byLabel(t, c.get(t, c.master), "Ogro")
	if !slices.Contains(ogre.GetConditions(), restrainedC) {
		t.Fatal("the ogre is not restrained: the test proves nothing")
	}
	after := c.mustRemove(t, c.get(t, c.master), "Toren")
	ogre = byLabel(t, after, "Ogro")
	if slices.Contains(ogre.GetConditions(), restrainedC) || cardOf(t, ogre, entangleFx) != nil || len(zonesOf(after, entangleKey)) != 0 {
		t.Errorf("the ogre = conditions %v, effects %v, areas %v; want it free", ogre.GetConditions(), ogre.GetEffects(), zonesOf(after, entangleKey))
	}
	c.oneActive(t, c.caio, entangleKey)
}

func TestRemoveCasterOnTurnItsThingsEndBeforeTheNextTurnStarts(t *testing.T) {
	t.Parallel()
	c := zoneCave(t)
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
		npcRolls: []int{1, 15},
		players:  map[string]int32{"Toren": 20, "Pensantus": 1, "Brisa": 1},
		reveal:   []string{"Ogro", "Goblin"},
		at:       map[string][2]int32{"Toren": {5, 7}, "Pensantus": {20, 3}, "Brisa": {20, 5}, "Ogro": {20, 8}, "Goblin": {7, 7}},
	})
	c.castSpiritGuardians(t, 3)
	c.mustAddEffect(t, e, stunnedOn, []string{"Goblin"}, c.untilTurnEnd(t, "Toren", ""))
	before, _, _ := c.hp(t, "Goblin")
	e = c.mustRemove(t, e, "Toren")
	c.wantOnTurn(t, "the goblin is next", 1, "Goblin")
	if after, _, _ := c.hp(t, "Goblin"); after != before {
		t.Errorf("the goblin's hit points = %d, want %d: the aura left with its caster", after, before)
	}
	if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("a save of the aura is asked: %v", w)
	}
	if hasCondition(e, t, "Goblin", stunnedOn) {
		t.Errorf("the goblin starts its turn stunned: %v", byLabel(t, e, "Goblin").GetConditions())
	}
}

func TestRemoveCasterKeepsOneRunningCastAndComesBackAsItsSource(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren"), noCastRoll)
	e = a.mustRemove(t, e, "Brisa")
	a.oneActive(t, a.master, blessKey)
	var seconds int32
	if err := a.h.pool.QueryRow(t.Context(), `SELECT duration_seconds FROM spell_casts WHERE spell_key = $1 AND status = $2`, blessKey, castActive).Scan(&seconds); err != nil || seconds <= 0 || seconds > 60 {
		t.Errorf("time left of the cast = %d (%v), want at most the minute", seconds, err)
	}
	if cardOf(t, byLabel(t, e, "Toren"), blessKey) == nil {
		t.Fatal("Toren lost the Bless with its caster")
	}
	a.mustJoinLate(t, e, a.bri)
	a.wantSource(t, "after the caster is back", blessKey, "Brisa", 1)
}

func TestRemoveCombatantThatGrapplesOrIsGrappledLeavesNoHold(t *testing.T) {
	t.Parallel()
	t.Run("the leaver grapples", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		c := a.arena(t, arenaPlan{})
		c.grappleWon(t)
		speed := a.speedOf(t, "Pensantus")
		after := a.mustRemove(t, c.refresh(t), "Toren")
		if hasCondition(after, t, c.hob, contestrule.CondGrappled) || a.speedOf(t, c.hob) == 0 {
			t.Errorf("the hobgoblin = %v at %d ft, want it free (a hero moves %d)", byLabel(t, after, c.hob).GetConditions(), a.speedOf(t, c.hob), speed)
		}
		if got := c.state(t, a.master).GetGrapples(); len(got) != 0 {
			t.Errorf("grapples = %v, want none", got)
		}
	})
	t.Run("the leaver is grappled", func(t *testing.T) {
		t.Parallel()
		a := newArmed(t)
		c := a.arena(t, arenaPlan{at: map[string][2]int32{"Brisa": {5, 3}}})
		c.grappledByAttack(t, "Brisa", 16)
		after := a.mustRemove(t, c.refresh(t), "Brisa")
		if hasCondition(after, t, c.hob, contestrule.CondGrappled) || a.speedOf(t, c.hob) == 0 {
			t.Errorf("the hobgoblin = %v, want it free to move", byLabel(t, after, c.hob).GetConditions())
		}
		if got := c.state(t, a.master).GetGrapples(); len(got) != 0 {
			t.Errorf("grapples = %v, want none", got)
		}
		// Its 30 ft in full, on its own turn: it drags nobody.
		c.refresh(t)
		if _, err := c.moveTo(t, a.master, c.hob, 4, 9); err != nil {
			t.Fatalf("the hobgoblin walks its whole speed: %v", err)
		}
		if got := c.square(t, c.hob); got != [2]int32{4, 9} {
			t.Errorf("the hobgoblin stands on %v, want (4,9)", got)
		}
	})
}

func TestRemoveACreatureThePlayersSeeWritesItsLine(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.mustRemove(t, a.closeFight(t), "Goblin")
	for who, u := range map[string]*user{"the master": a.master, "a player": a.caio} {
		if got := a.leftLines(t, u, e); !slices.Equal(got, []string{"Goblin"}) {
			t.Errorf("%s reads %v, want one line of the Goblin", who, got)
		}
	}
}

func TestRemoveCombatantWhoseTurnsAnotherCastersEffectCounts(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Brisa")
	a.mustAddEffect(t, e, stunnedOn, []string{"Pensantus"}, func(r *playv1.AddLastingEffectRequest) {
		a.rounds(t, 5, "Brisa")(r)
		r.CasterId = a.id(t, "Toren")
	})
	read := func() (group, clock string) {
		t.Helper()
		if err := a.h.pool.QueryRow(t.Context(), `SELECT group_id::TEXT, ends_combatant_id::TEXT FROM combatant_states WHERE source_key = $1`,
			stunnedOn).Scan(&group, &clock); err != nil {
			t.Fatalf("read the effect: %v", err)
		}
		return group, clock
	}
	group, clock := read()
	if clock != a.id(t, "Brisa") {
		t.Fatal("the count is not on Brisa's turns: the test proves nothing")
	}
	a.mustRemove(t, e, "Brisa")
	a.wantSource(t, "after the removal", stunnedOn, "Toren", 1)
	if after, on := read(); after != group || on != a.id(t, "Pensantus") {
		t.Errorf("group %s counted on %s, want group %s counted on Pensantus", after, on, group)
	}
}

func TestRemoveAnNPCEndsWhatItsConcentrationHeld(t *testing.T) {
	t.Parallel()
	a := newBlessParty(t)
	e := a.closeFight(t)
	a.heldByHand(t, e, "spell:hold-person", "Toren", "Goblin")
	a.heldByHand(t, e, "spell:hold-person", "Pensantus", "Goblin")
	for _, who := range []string{"Toren", "Pensantus"} {
		if cardOf(t, byLabel(t, a.get(t, a.master), who), "spell:hold-person") == nil {
			t.Fatalf("%s holds no effect: the test proves nothing", who)
		}
	}
	a.mustRemove(t, e, "Goblin")
	a.wantUntouched(t, "Toren")
	a.wantUntouched(t, "Pensantus")
}

// Whoever a spell of the removed creature held is free in the answer of the removal itself (#2082).
func TestRemoveAnNPCFreesWhoItsSpellHeldInTheSameStep(t *testing.T) {
	t.Parallel()
	t.Run("a Hold Person", func(t *testing.T) {
		t.Parallel()
		a := newBlessParty(t)
		e := a.closeFight(t) // Toren's turn
		a.heldByHand(t, e, "spell:hold-person", "Toren", "Goblin")
		if _, err := a.action(t, a.caio, e, "Toren", "standard:dodge"); connect.CodeOf(err) != connect.CodeFailedPrecondition {
			t.Fatalf("TakeAction(Toren held) error = %v, want failed_precondition", err)
		}
		after := a.mustRemove(t, e, "Goblin")
		if got := byLabel(t, after, "Toren").GetConditions(); len(got) != 0 {
			t.Errorf("Toren's conditions in the answer of the removal = %v, want none", got)
		}
		if _, err := a.action(t, a.caio, after, "Toren", "standard:dodge"); err != nil {
			t.Errorf("TakeAction(Toren freed) error = %v", err)
		}
	})
	t.Run("a Shield of Faith", func(t *testing.T) {
		t.Parallel()
		a := newBlessParty(t)
		e := a.closeFight(t)
		before := byLabel(t, e, "Toren").GetArmorClassBonus()
		a.heldByHand(t, e, shieldOfFaithKey, "Toren", "Goblin")
		if got := byLabel(t, a.get(t, a.master), "Toren").GetArmorClassBonus(); got != before+2 {
			t.Fatalf("Toren's bonus under the spell = %d, want %d", got, before+2)
		}
		if got := byLabel(t, a.mustRemove(t, e, "Goblin"), "Toren").GetArmorClassBonus(); got != before {
			t.Errorf("Toren's bonus in the answer of the removal = %d, want %d", got, before)
		}
	})
}
