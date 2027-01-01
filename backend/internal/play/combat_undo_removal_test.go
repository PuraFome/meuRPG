package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a removal from a running fight: whoever left is back as it was, with what it held, what
// held it and the turn, and the action before the removal can then be taken back too (#2087).

// removalCase is a fight ready for the master to take out the combatant with the label, and the undoable action made
// right before that.
type removalCase struct {
	a     *armed
	e     *playv1.Encounter
	label string
	act   func(t *testing.T)
}

// goesBack makes the action, removes the combatant, takes the removal back with no difference, and then takes back the
// action too, with the picture from before it.
func (r removalCase) goesBack(t *testing.T) {
	t.Helper()
	w := newUndoWatch(t, r.a)
	first := w.picture(t)
	r.act(t)
	w.run(t, "the removal of "+r.label, nil, func() { r.a.mustRemove(t, r.e, r.label) })
	r.a.undoLast(t, r.e)
	wantNoDifference(t, "after the undo of the action before the removal", first, w.picture(t))
}

func wantNoDifference(t *testing.T, when string, before, after []string) {
	t.Helper()
	if d := difference(before, after); len(d) != 0 {
		t.Errorf("%s the combat differs:\n%v", when, d)
	}
}

func allGoBack(t *testing.T, cases map[string]func(t *testing.T) removalCase) {
	t.Helper()
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			setup(t).goesBack(t)
		})
	}
}

// poisons is the master's condition on a bystander: an action the undo takes back.
func (a *armed) poisons(e *playv1.Encounter, label string) func(t *testing.T) {
	return func(t *testing.T) {
		t.Helper()
		a.setConditions(t, e, label, "condition:poisoned")
	}
}

// hurts is the master's one point of damage on a creature.
func (a *armed) hurts(e *playv1.Encounter, label string) func(t *testing.T) {
	return func(t *testing.T) {
		t.Helper()
		if _, err := a.adjustHP(t, e, label, damageHP(1)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", label, err)
		}
	}
}

func TestUndoRemoval_ACreatureOfTheMasterComesBackWhole(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"a goblin hurt, held, with a condition and next in order": heldGoblinLeaves,
		"a hidden goblin": hiddenGoblinLeaves,
		"a goblin whose turn waits for its last save":        goblinAwaitingSave,
		"an NPC caster whose concentration holds two heroes": casterHoldingTwo,
	})
}

func heldGoblinLeaves(t *testing.T) removalCase {
	t.Helper()
	a := newBlessParty(t)
	e := a.passTo(t, a.closeFight(t), "Pensantus")
	a.heldByHand(t, e, holdPerson, "Goblin", "Pensantus")
	a.setConditions(t, e, "Goblin", "condition:poisoned")
	return removalCase{a, e, "Goblin", a.hurts(e, "Goblin")}
}

func hiddenGoblinLeaves(t *testing.T) removalCase {
	t.Helper()
	a := newArmed(t)
	e := a.closeFight(t)
	a.markHidden(t, "Goblin", true)
	return removalCase{a, e, "Goblin", a.hurts(e, "Goblin")}
}

// goblinAwaitingSave: the end of the goblin's turn asks the save of Hold Person and the turn waits for it.
func goblinAwaitingSave(t *testing.T) removalCase {
	t.Helper()
	a := newBlessParty(t)
	e := a.closeFight(t)
	a.mustAddEffect(t, e, holdPerson, []string{"Goblin"}, a.rounds(t, 10, "Goblin"))
	a.passTo(t, e, "Goblin")
	return removalCase{a, e, "Goblin", func(t *testing.T) {
		t.Helper()
		a.mustEndTurnRaw(t, e)
		a.wantWritten(t, `SELECT count(*) FROM reaction_windows WHERE status = 'open' AND kind = 'effect_save'`)
	}}
}

func casterHoldingTwo(t *testing.T) removalCase {
	t.Helper()
	a := newBlessParty(t)
	e := a.closeFight(t)
	a.heldByHand(t, e, holdPerson, "Toren", "Goblin")
	a.heldByHand(t, e, holdPerson, "Pensantus", "Goblin")
	return removalCase{a, e, "Goblin", a.poisons(e, "Brisa")}
}

func TestUndoRemoval_TheTurnAndTheRoundComeBack(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"a character on turn, its turn passed": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			e := a.closeFight(t)
			return removalCase{a, e, "Toren", func(t *testing.T) {
				t.Helper()
				a.mustAct(t, a.caio, e, "Toren")
			}}
		},
		"the last of the round, so a new round begins": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			e := a.passTo(t, a.closeFight(t), "Brisa")
			return removalCase{a, e, "Brisa", a.hurts(e, "Goblin")}
		},
		"a character with an older attack line": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			e := a.closeFight(t)
			return removalCase{a, e, "Toren", func(t *testing.T) {
				t.Helper()
				a.h.roller.queue(1) // a natural 1 misses: no damage is left open
				a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", inAppRoll)
			}}
		},
	})
}

func TestUndoRemoval_AGrappleComesBack(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"the one that grapples": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			c := a.arena(t, arenaPlan{})
			c.grappleWon(t)
			e := c.refresh(t)
			return removalCase{a, e, "Toren", a.poisons(e, "Brisa")}
		},
		"the one that is grappled": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			c := a.arena(t, arenaPlan{at: map[string][2]int32{"Brisa": {5, 3}}})
			c.grappledByAttack(t, "Brisa", 16)
			e := c.refresh(t)
			return removalCase{a, e, "Brisa", a.poisons(e, "Toren")}
		},
	})
}

func TestUndoRemoval_ACasterComesBackWithWhatItsSpellsHold(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"a player's Web that holds the goblin": func(t *testing.T) removalCase {
			t.Helper()
			c, e, _ := webOverTheGoblin(t)
			return removalCase{c.armed, e, "Pensantus", c.poisons(e, "Brisa")}
		},
		"a player's Entangle that holds the ogre": func(t *testing.T) removalCase {
			t.Helper()
			c := entangleCave(t)
			c.entangleFight(t)
			c.h.roller.queue(5)
			c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(18, 3), nil)
			e := c.get(t, c.master)
			return removalCase{c.armed, e, "Toren", c.poisons(e, "Brisa")}
		},
		"a player's Spirit Guardians around it": func(t *testing.T) removalCase {
			t.Helper()
			c := zoneCave(t)
			e := c.zoneFight(t)
			c.castSpiritGuardians(t, 3)
			return removalCase{c.armed, e, "Toren", c.poisons(e, "Brisa")}
		},
		"a Bless that stays on others": func(t *testing.T) removalCase {
			t.Helper()
			a := newBlessParty(t)
			e := a.passTo(t, a.closeFight(t), "Brisa")
			a.mustCast(t, a.bia, e, "Brisa", blessKey, slotOfLevel(1), a.at(t, "Toren", "Pensantus"), noCastRoll)
			return removalCase{a, e, "Brisa", a.poisons(e, "Goblin")}
		},
		"a hero under an effect that goes home with it": func(t *testing.T) removalCase {
			t.Helper()
			a := newBlessParty(t)
			e := a.closeFight(t)
			a.catalogEffect(t, e, "spell:longstrider", "Pensantus", "")
			return removalCase{a, e, "Pensantus", a.poisons(e, "Brisa")}
		},
	})
}

func TestUndoRemoval_MountsAndCreaturesComeBack(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"a mount under its rider": func(t *testing.T) removalCase {
			t.Helper()
			return riddenRemoval(t, "Ogro")
		},
		"a rider on its mount": func(t *testing.T) removalCase {
			t.Helper()
			return riddenRemoval(t, "Toren")
		},
		"a character whose steed leaves with it": func(t *testing.T) removalCase {
			t.Helper()
			a, e := steedFight(t, true)
			return removalCase{a, e, "Aurélio", a.poisons(e, "Toren")}
		},
		"a druid with summoned wolves": func(t *testing.T) removalCase {
			t.Helper()
			a, e := wolvesIn(t)
			return removalCase{a, e, "Sálvia", a.poisons(e, "Toren")}
		},
		"a character with the sight through its familiar on": func(t *testing.T) removalCase {
			t.Helper()
			s := newShapers(t)
			s.nanquim(t)
			e := s.pensantusFirst(t, nil)
			return removalCase{s.armed, e, "Pensantus", func(t *testing.T) {
				t.Helper()
				s.mustSight(t, s.ana, s.pens, true)
			}}
		},
	})
}

// riddenRemoval is Toren about to ride the Ogro, which is the action made before the removal of label.
func riddenRemoval(t *testing.T, label string) removalCase {
	t.Helper()
	c := newCave(t)
	c.fight(t)
	c.steed(t)
	c.mustMove(t, c.master, "Goblin 1", 9, 7)
	e := c.get(t, c.master)
	return removalCase{c.armed, e, label, func(t *testing.T) {
		t.Helper()
		c.mustMount(t, c.caio, "Toren", "Ogro")
	}}
}

func TestUndoRemoval_WhatACharacterCarriesComesBack(t *testing.T) {
	t.Parallel()
	allGoBack(t, map[string]func(t *testing.T) removalCase{
		"a frenzied rage, with its exhaustion level": func(t *testing.T) removalCase {
			t.Helper()
			a, e := berserkerTable(t, 3, "subclass:berserker")
			return removalCase{a, e, "Brisa", func(t *testing.T) {
				t.Helper()
				if _, err := a.rage(t, e, true); err != nil {
					t.Fatalf("TakeAction(Rage, frenzy) error = %v", err)
				}
			}}
		},
		"a bard's die": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			e := a.closeFight(t)
			a.giveCombatantDie(t, "Toren", e)
			return removalCase{a, e, "Toren", a.poisons(e, "Brisa")}
		},
		"a state of the table that lasts some rounds": func(t *testing.T) removalCase {
			t.Helper()
			r := newStanceRig(t, stanceEffects("10"))
			return removalCase{r.a, r.e, "Toren", func(t *testing.T) {
				t.Helper()
				r.mustToggle(t, stanceName, false)
			}}
		},
		"a readied action": func(t *testing.T) removalCase {
			t.Helper()
			a := newArmed(t)
			e := a.closeFight(t)
			return removalCase{a, e, "Toren", func(t *testing.T) {
				t.Helper()
				a.mustReady(t, a.caio, a.readyAttack(t, e))
			}}
		},
		"a question waiting that had spent the Inspiration": func(t *testing.T) removalCase {
			t.Helper()
			f := newHalflingFavorFight(t)
			f.spentOnLucky(t)
			return removalCase{f.armed, f.e, "Toren", f.poisons(f.e, "Brisa")}
		},
	})
}

func TestUndoRemoval_TwoRemovalsGoBackOneAfterTheOther(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.closeFight(t)
	w := newUndoWatch(t, a)
	first := w.picture(t)
	a.poisons(e, "Brisa")(t)
	before := w.picture(t)
	a.mustRemove(t, e, "Goblin")
	between := w.picture(t)
	a.mustRemove(t, e, "Pensantus")
	a.undoLast(t, e)
	wantNoDifference(t, "after the undo of the second removal", between, w.picture(t))
	a.undoLast(t, e)
	wantNoDifference(t, "after the undo of the first removal", before, w.picture(t))
	a.undoLast(t, e)
	wantNoDifference(t, "after the undo of the action before both", first, w.picture(t))
}

func TestUndoRemoval_WhoLeftIsNoLongerNamed(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.closeFight(t)
	a.mustRemove(t, e, "Toren")
	a.wantLeft(t, a.master, "removed", []string{"Toren"})
	a.undoLast(t, e)
	a.wantLeft(t, a.master, "after the undo")
	a.wantLeft(t, a.caio, "after the undo, its player")
	a.endCombat(t, e)
	a.wantLeft(t, a.master, "after the end")
}

func TestUndoRemoval_TheHighlightsCountTheHeroOnce(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.closeFight(t)
	res := a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
	d := a.mustDamage(t, a.caio, e, res.GetPendingDamage().GetId(), typedDamage(1)).GetPendingDamage()
	if d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
		if _, err := a.settle(t, a.master, e, d.GetId(), true); err != nil {
			t.Fatalf("ApplyPendingDamage() error = %v", err)
		}
	}
	a.mustRemove(t, e, "Toren")
	a.undoLast(t, e)
	a.endEncounter(t, e)
	wantOneToren(t, "the combat", a.mustHighlights(t, a.master, e).GetCharacters())

	sessions, err := a.master.play.ListGameSessions(t.Context(), connect.NewRequest(&playv1.ListGameSessionsRequest{CampaignId: a.campaignID}))
	if err != nil {
		t.Fatalf("ListGameSessions() error = %v", err)
	}
	sum, err := a.summary(t, a.master, a.master.end(t, sessions.Msg.GetGameSessions()[0]).GetId())
	if err != nil {
		t.Fatalf("GetSessionSummary() error = %v", err)
	}
	var players []*playv1.CharacterHighlights
	for _, p := range sum.GetPlayers() {
		players = append(players, p.GetHighlights())
	}
	wantOneToren(t, "the session", players)
}

// wantOneToren requires one row of Toren, with the 4 points of damage of its one blow.
func wantOneToren(t *testing.T, where string, rows []*playv1.CharacterHighlights) {
	t.Helper()
	var dealt []int32
	for _, r := range rows {
		if r.GetName() == "Toren" {
			dealt = append(dealt, r.GetDamageDealt())
		}
	}
	if len(dealt) != 1 || dealt[0] != 4 {
		t.Errorf("%s: Toren's rows dealt %v, want one of 4", where, dealt)
	}
}
