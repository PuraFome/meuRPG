package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Snapshot scenarios (undoWatch) of actions that close a reaction window, an offer or a readied
// action, or that pass a turn. The PROBE lines read what the app does after the undo.

// labelOnTurn is the label of the combatant on turn, or "" for none.
func labelOnTurn(e *playv1.Encounter) string {
	for _, c := range e.GetCombatants() {
		if c.GetId() == e.GetCurrentCombatantId() {
			return c.GetLabel()
		}
	}
	return ""
}

// A held dragon ended its turn and its save waits. The master takes it to 0 hit points, which closes
// the save and passes the turn; the undo should give back the hit points, the save and the turn.
func TestUndoOfHitPointChangeClosingAnEffectSaveBringsTheSaveBack(t *testing.T) {
	t.Parallel()
	a, e, _ := heldDragon(t)
	w := newUndoWatch(t, a)

	w.run(t, "a damage to 0 that closes the end-of-turn save", nil, func() {
		if _, err := a.adjustHP(t, e, "Draco", damageHP(999)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if win := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); win != nil {
			t.Fatalf("the save window after the damage = %v, want none", win)
		}
		if got := labelOnTurn(a.get(t, a.master)); got == "" || got == "Draco" {
			t.Fatalf("on turn after the damage = %q, want the turn passed", got)
		}
	})
	now := a.get(t, a.master)
	t.Logf("PROBE on turn after the undo: %q, round %d", labelOnTurn(now), now.GetRound())
	t.Logf("PROBE the save waits after the undo: %v", a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil)
}

// It is the wolves' turn and their druid ends the concentration, which dismisses them and passes the
// turn; the undo should bring back the wolves on their turn.
func TestUndoOfEndingConcentrationInTheCreaturesTurnGivesTheTurnBack(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	e = a.mustEndTurn(t, a.bia, e)
	wolves := a.get(t, a.master).GetCurrentCombatantId()
	if got := labelOnTurn(a.get(t, a.master)); got != "Lobo atroz 1" && got != "Lobo atroz 2" {
		t.Fatalf("on turn = %q, want a wolf", got)
	}
	w := newUndoWatch(t, a)

	w.run(t, "ending a concentration in the creatures' turn", nil, func() {
		if _, err := a.conditions(t, a.bia, e, "Sálvia", nil, false, true); err != nil {
			t.Fatalf("SetCombatantConditions() error = %v", err)
		}
		now := a.get(t, a.master)
		if got := labelOnTurn(now); len(now.GetCombatants()) != 4 || got == "" {
			t.Fatalf("after ending the concentration: %d combatants, %q on turn, want the wolves out and the turn passed", len(now.GetCombatants()), got)
		}
	})
	now := a.get(t, a.master)
	t.Logf("PROBE on turn after the undo: %q, round %d, the same combatant id on turn: %v", labelOnTurn(now), now.GetRound(), now.GetCurrentCombatantId() == wolves)
}

// A monk caught a missile and throws it back, spending 1 ki and closing the window; the undo of the
// throw should give back the ki and the window.
func TestUndoOfDeflectMissilesThrowGivesTheKiAndTheThrowBack(t *testing.T) {
	t.Parallel()
	a, e := reactorFight(t, monkThree)
	hit := a.mustAttack(t, a.master, e, "Goblin", shortBow, "Reator", disadvantage(15))
	a.mustDamage(t, a.master, e, hit.GetPendingDamage().GetId(), typedDamage(6))
	win := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES)
	a.mustAnswer(t, a.ana, e, win.GetId(), func(r *playv1.AnswerReactionRequest) {
		r.Answer, r.Roll = playv1.ReactionChoice_REACTION_CHOICE_USE, &playv1.AnswerReactionRequest_Typed{Typed: 8}
	})
	w := newUndoWatch(t, a)

	w.run(t, "the throw back of Deflect Missiles", nil, func() {
		if _, err := a.throwBack(t, a.ana, e, win.GetId(), "Reator", "Goblin", disadvantage(15)); err != nil {
			t.Fatalf("RollAttack(throw back) error = %v", err)
		}
		if got := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_DEFLECT_MISSILES); got != nil {
			t.Fatalf("the throw's window after the throw = %v, want none", got)
		}
	})
	used, total := resourceUsed(a.vitals(t, a.pens), "ki")
	t.Logf("PROBE ki used after the undo: %d of %d", used, total)
	_, err := a.throwBack(t, a.ana, e, win.GetId(), "Reator", "Goblin", disadvantage(15))
	t.Logf("PROBE a second throw RollAttack() error = %v", err)
}

// A monk's melee hit offers Stunning Strike. The master undoes the attack; the offer should go with
// the hit, and a use of it should be refused.
func TestUndoOfAttackTakesTheStunningStrikeOfferAway(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:monk", 5, ""), abilities(10, 16, 14, 14, 8), nil, nil, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 16, 8), nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, abilities(10, 16, 14, 10, 8), []string{rapier}, nil)
	})
	e := a.threeAndAGoblin(t)
	w := newUndoWatch(t, a)
	var offer string

	w.run(t, "a melee hit that offers Stunning Strike", nil, func() {
		wantHit(t, "a melee hit", a.mustAttack(t, a.caio, e, "Toren", unarmed, "Goblin", d20(15)), hit)
		offers := ridersOfKind(a.get(t, a.caio), playv1.HitRiderKind_HIT_RIDER_KIND_STUNNING_STRIKE)
		if len(offers) != 1 {
			t.Fatalf("Stunning Strike offers = %v, want one", offers)
		}
		offer = offers[0].GetId()
	})
	t.Logf("PROBE offers after the undo: %d", len(a.get(t, a.caio).GetHitRiders()))
	_, err := a.useRider(t, a.caio, e, offer, playv1.HitRiderChoice_HIT_RIDER_CHOICE_STUN)
	t.Logf("PROBE UseHitRider(stun) error = %v", err)
	used, _ := resourceUsed(a.vitals(t, a.toren), "ki")
	t.Logf("PROBE ki used after that call: %d", used)
}

// A hit on Pensantus waits for Shield. The master stuns him, which closes the window and lets the hit
// go on; the undo should bring back the window with the hit waiting for it.
func TestUndoOfConditionClosingAShieldWindowOpensItAgain(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFightNPCFirst(t)
	id := a.mustAttack(t, a.master, e, "Capitão Goblin", sword, "Pensantus", d20(9)).GetPendingDamage().GetId()
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_SHIELD) == nil {
		t.Fatalf("windows = %v, want Pensantus's Shield", a.windows(t, a.master))
	}
	w := newUndoWatch(t, a)

	w.run(t, "a condition that closes a Shield window", nil, func() {
		if _, err := a.conditions(t, a.master, e, "Pensantus", []string{"condition:stunned"}, true, false); err != nil {
			t.Fatalf("SetCombatantConditions() error = %v", err)
		}
		if win := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_SHIELD); win != nil {
			t.Fatalf("the Shield window after the condition = %v, want none", win)
		}
	})
	t.Logf("PROBE the Shield window is open after the undo: %v", a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_SHIELD) != nil)
	_, err := a.useReaction(t, a.ana, e, id, slotOfLevel(1))
	t.Logf("PROBE UseReaction(Shield) error = %v", err)
}

// shieldWindows are the open Shield windows the master reads.
func shieldWindows(t *testing.T, a *armed) []*playv1.ReactionWindow {
	t.Helper()
	var out []*playv1.ReactionWindow
	for _, w := range a.windows(t, a.master) {
		if w.GetKind() == playv1.ReactionKind_REACTION_KIND_SHIELD {
			out = append(out, w)
		}
	}
	return out
}

// Two rays of Scorching Ray hit a Mage, each with a Shield window. It answers one with Shield, which
// closes the other; the undo should open both windows again.
func TestUndoOfShieldAgainstOneRayOpensBothWindowsAgain(t *testing.T) {
	t.Parallel()
	a, e := monsterFightOn(t, newTableCasters(t), mageKey, "Mago")
	e = a.passTo(t, e, "Pensantus")
	a.h.roller.queue(10, 10, 2) // two rays at the Mage hit, the one at the Goblin misses
	a.mustCast(t, a.ana, e, "Pensantus", scorchingRay, slotOfLevel(2), []*playv1.SpellTarget{darts(a, t, "Mago", 2), darts(a, t, "Goblin", 1)}, poolInApp)
	open := shieldWindows(t, a)
	if len(open) != 2 {
		t.Fatalf("Shield windows = %v, want one for each ray on the Mage", a.windows(t, a.master))
	}
	w := newUndoWatch(t, a)

	w.run(t, "Shield against one of two rays", nil, func() {
		a.mustAnswer(t, a.master, e, open[0].GetId(), useAnswer(1))
		if got := shieldWindows(t, a); len(got) != 0 {
			t.Fatalf("Shield windows after Shield = %v, want none", got)
		}
	})
	left := shieldWindows(t, a)
	t.Logf("PROBE Shield windows open after the undo: %d", len(left))
	if len(left) > 0 {
		_, err := a.answerReaction(t, a.master, e, left[0].GetId(), passAnswer)
		t.Logf("PROBE passing on the first of them AnswerReaction() error = %v", err)
		t.Logf("PROBE Shield windows open after that pass: %d", len(shieldWindows(t, a)))
	}
}

// Toren walked out of a goblin's reach and the goblin's offer waits. The master takes the goblin to
// 0 hit points; the undo should give the goblin back with its offer waiting.
func TestUndoOfDefeatingAReactorGivesItsOpportunityOfferBack(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.oppFight(t)
	c.leaveGoblin(t)
	offers := c.offersOf(t, c.master)
	if len(offers) != 1 {
		t.Fatalf("offers = %v, want Goblin 1's", offers)
	}
	w := newUndoWatch(t, c.armed)

	w.run(t, "a damage to 0 on the reactor of an offer", nil, func() {
		if _, err := c.adjustHP(t, e, "Goblin 1", damageHP(999)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if got := c.offersOf(t, c.master); len(got) != 0 {
			t.Fatalf("offers after the goblin fell = %v, want none", got)
		}
	})
	t.Logf("PROBE offers waiting after the undo: %d", len(c.offersOf(t, c.master)))
	t.Logf("PROBE DeclineOpportunity() error = %v", c.decline(t, c.master, offers[0].GetId()))
}

// A goblin readied an attack. The master takes it to 0 hit points, which loses the readied action;
// the undo should give the goblin back with its action waiting.
func TestUndoOfDefeatingAReadierGivesItsReadiedActionBack(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.passTo(t, a.threeAndAGoblin(t), "Goblin")
	a.mustReady(t, a.master, &playv1.ReadyActionRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: sword, TargetCombatantId: a.id(t, "Toren"),
	})
	w := newUndoWatch(t, a)

	w.run(t, "a damage to 0 on a readier", nil, func() {
		if _, err := a.adjustHP(t, e, "Goblin", damageHP(999)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		if got := a.readiedStatus(t, "Goblin"); got != readiedLost {
			t.Fatalf("the goblin's readied rows = %q, want one lost", got)
		}
	})
	t.Logf("PROBE the goblin's readied rows after the undo: %q", a.readiedStatus(t, "Goblin"))
	goblin := byLabel(t, a.get(t, a.master), "Goblin")
	t.Logf("PROBE the goblin reads a readied action: %v, action used: %v", goblin.GetReadied() != nil, goblin.GetActionUsed())
	probeNextUndo(t, a, "the undo of the Ready")
}
