package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The saving throw a web's effect asks at the start of a turn, once it has a result, is the web's one catch of that
// creature on that turn (RN-37). Each row answers that save and then takes the creature out and back in.

// goblinStart is the web over the goblin at the start of the goblin's turn: the master has its save to roll. The goblin is
// the second of an initiative group, after the ogre: the turn is named after the ogre.
func goblinStart(t *testing.T) *cave {
	t.Helper()
	c, _, _ := webOverTheGoblin(t)
	c.toStartOf(t, "Goblin")
	c.startSave(t, c.master)
	if e := c.get(t, c.master); e.GetCurrentCombatantId() != c.id(t, "Ogro") {
		t.Fatalf("turn group = %v, want the goblin second to the ogre", e.GetTurnGroupIds())
	}
	c.emptyTheDice()
	return c
}

// torenStart is a web that caught Toren, a player's character, at the start of his turn: his save is asked.
func torenStart(t *testing.T) *cave {
	t.Helper()
	c := newCaveOf(t, 9, []string{webKey}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:cleric", "race:human", 7, abilities(14, 12, 14, 16, 10),
			[]string{maceKey}, []string{sacredFlame}, nil, []string{blessKey})
	})
	c.passTo(t, c.zoneFight(t), "Pensantus")
	c.mustMove(t, c.master, "Toren", 16, 7)
	c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(16, 7), nil)
	c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Toren"))
	c.toStartOf(t, "Toren")
	c.startSave(t, c.caio)
	c.emptyTheDice()
	return c
}

// emptyTheDice drops what the setup queued and nothing rolled.
func (c *cave) emptyTheDice() {
	c.h.roller.mu.Lock()
	defer c.h.roller.mu.Unlock()
	c.h.roller.faces = nil
}

// toStartOf ends turns, as the master, until the turn of the creature begins, and leaves its saves to be answered (nextTurnOf
// skips them).
func (c *cave) toStartOf(t *testing.T, label string) {
	t.Helper()
	for range 12 {
		e, err := c.endTurnRaw(t, c.master, c.get(t, c.master), true)
		if err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
		if id := c.id(t, label); e.GetCurrentCombatantId() == id || slices.Contains(e.GetTurnGroupIds(), id) {
			return
		}
	}
	t.Fatalf("%s never came on turn", label)
}

func (c *cave) startSave(t *testing.T, u *user) *playv1.ReactionWindow {
	t.Helper()
	w := c.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatalf("no save is asked: windows = %v", c.windows(t, c.master))
	}
	return w
}

func (c *cave) answerStart(t *testing.T, u *user, set func(*playv1.RollEffectSaveRequest)) *playv1.RollEffectSaveResponse {
	t.Helper()
	res, err := c.rollEffectSave(t, u, c.get(t, c.master), c.startSave(t, u).GetId(), set)
	if err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	return res
}

func effectSaveInApp(r *playv1.RollEffectSaveRequest) {
	r.Roll = &playv1.RollEffectSaveRequest_RollInApp{RollInApp: true}
}

func effectSaveSkip(r *playv1.RollEffectSaveRequest) {
	r.Roll = &playv1.RollEffectSaveRequest_Skip{Skip: true}
}

// outAndIn has the master take the creature out of the web, which frees it, and bring it back.
func (c *cave) outAndIn(t *testing.T, label string, out, in [2]int32) {
	t.Helper()
	c.mustMove(t, c.master, label, out[0], out[1])
	c.wantWebbed(t, label, false)
	c.h.roller.queue(1) // a catch of a non-player is rolled at once
	c.mustMove(t, c.master, label, in[0], in[1])
}

// wantNotCaught says the web asked nothing and holds nothing.
func (c *cave) wantNotCaught(t *testing.T, label string) {
	t.Helper()
	if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("%s is asked a second save on the turn: %v", label, w)
	}
	c.wantWebbed(t, label, false)
}

func (c *cave) goblinOutAndIn(t *testing.T) {
	t.Helper()
	c.outAndIn(t, "Goblin", [2]int32{15, 7}, [2]int32{20, 7})
}

func (c *cave) torenOutAndIn(t *testing.T) {
	t.Helper()
	c.outAndIn(t, "Toren", [2]int32{13, 7}, [2]int32{16, 7})
}

func TestWebStartSaveWithAResultIsTheCatchOfTheTurn(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int32{"passed": 20, "failed": 1} {
		t.Run("the master rolls in the app for an NPC, "+name, func(t *testing.T) {
			t.Parallel()
			c := goblinStart(t)
			c.h.roller.queue(int(face))
			if res := c.answerStart(t, c.master, effectSaveInApp).GetResult(); res.GetD20() != face {
				t.Fatalf("the save rolled %v, want a %d", res, face)
			}
			c.goblinOutAndIn(t)
			c.wantNotCaught(t, "Goblin")
		})
	}
	t.Run("the player rolls in the app", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.h.roller.queue(20)
		c.answerStart(t, c.caio, effectSaveInApp)
		c.torenOutAndIn(t)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("the player types the d20", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.answerStart(t, c.caio, effectSaveFace(20))
		c.torenOutAndIn(t)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("the master answers for the player", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		c.torenOutAndIn(t)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("an NPC walks across after it", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Goblin"))
		c.thinWeb(t) // one column, 15: the goblin, at column 20, is left outside
		c.mustMove(t, c.master, "Goblin", 13, 7)
		c.wantWalk(t, c.master, "Goblin", 17, 17, false, false)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("a player walks across after it", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.answerStart(t, c.caio, effectSaveFace(20))
		c.mustMove(t, c.master, "Toren", 13, 7)
		c.wantWalk(t, c.caio, "Toren", 19, 19, false, false)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("a player walks out after it and comes back", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.answerStart(t, c.caio, effectSaveFace(20))
		c.wantWalk(t, c.caio, "Toren", 13, 13, false, false)
		c.wantWalk(t, c.caio, "Toren", 16, 16, false, false)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("held for a bonus die, then answered", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.giveCombatantDie(t, "Toren", c.get(t, c.master))
		res := c.answerStart(t, c.caio, effectSaveFace(2))
		if res.GetResult() != nil {
			t.Fatalf("the d20 was not kept for the die: %v", res)
		}
		if _, err := c.answerHeldRoll(t, c.caio, res.GetHeldRollOffer().GetHoldId(), dieAnswer(false)); err != nil {
			t.Fatalf("AnswerHeldRoll() error = %v", err)
		}
		c.torenOutAndIn(t)
		c.wantNotCaught(t, "Toren")
	})
	t.Run("legendary resistance", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 9, []string{webKey}, func(a *armed) *charactersv1.Character {
			return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
		})
		e := c.lichFight(t)
		c.passTo(t, e, "Pensantus")
		c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(8, 7), nil)
		c.declineCounterspell(t)
		c.toStartOf(t, "Lich")
		c.answerStart(t, c.master, resisting(effectSaveFace(1)))
		c.outAndIn(t, "Lich", [2]int32{14, 7}, [2]int32{8, 7})
		c.wantNotCaught(t, "Lich")
	})
	t.Run("the next turn asks again", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.nextTurnOf(t, "Toren") // the whole turn of the group ends
		c.toStartOf(t, "Goblin")
		c.emptyTheDice()
		c.h.roller.queue(1)
		c.mustMove(t, c.master, "Goblin", 20, 7)
		c.wantWebbed(t, "Goblin", true)
	})
}

// The turn of a group is one turn from its start to its end: a member that ends its part, or leaves the fight, takes
// no catch of the turn away, though the current combatant becomes the next member of the group (RN-20).
func TestWebCatchOfTheTurnOfAGroup(t *testing.T) {
	t.Parallel()
	ogreEnds := func(t *testing.T, c *cave) {
		t.Helper()
		c.mustEndPart(t, c.master, c.get(t, c.master), "Ogro")
		if e := c.get(t, c.master); e.GetCurrentCombatantId() != c.id(t, "Goblin") {
			t.Fatalf("current = %v, want the goblin, the other member of the group", e.GetCurrentCombatantId())
		}
	}
	t.Run("the first member ends its part after a passed start save", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		ogreEnds(t, c)
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("the first member leaves the fight", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		if _, err := c.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, "Ogro"), IdempotencyKey: newKey(),
		})); err != nil {
			t.Fatalf("RemoveCombatant(Ogro) error = %v", err)
		}
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("a catch on entering counts too", func(t *testing.T) {
		t.Parallel()
		c, _, _ := webOverTheGoblin(t)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.toStartOf(t, "Goblin")
		c.emptyTheDice()
		c.h.roller.queue(20)
		c.mustMove(t, c.master, "Goblin", 20, 7)
		c.wantWebbed(t, "Goblin", false)
		ogreEnds(t, c)
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("two players' characters, the second walks across", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 9, []string{webKey}, func(a *armed) *charactersv1.Character {
			return a.caio.caster(t, a.campaignID, "Toren", "class:cleric", "race:human", 7, abilities(14, 12, 14, 16, 10),
				[]string{maceKey}, []string{sacredFlame}, nil, []string{blessKey})
		})
		fight := c.start(t, plan{
			npcs:     []*playv1.Participant{{CharacterId: c.ogre.GetId()}, {CharacterId: c.goblins.GetId()}},
			npcRolls: []int{2, 2},
			players:  map[string]int32{"Toren": 18, "Brisa": 15, "Pensantus": 10},
			reveal:   []string{"Ogro", "Goblin"},
			at:       map[string][2]int32{"Toren": {5, 7}, "Pensantus": {12, 7}, "Brisa": {3, 7}, "Ogro": {7, 7}, "Goblin": {20, 7}},
		})
		c.passTo(t, fight, "Pensantus")
		c.mustMove(t, c.master, "Toren", 16, 7)
		c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(16, 7), nil)
		c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Toren"))
		c.toStartOf(t, "Toren")
		c.startSave(t, c.caio)
		c.emptyTheDice()
		c.answerStart(t, c.caio, effectSaveFace(20))
		e := c.get(t, c.master)
		if e.GetCurrentCombatantId() != c.id(t, "Brisa") || !slices.Contains(e.GetTurnGroupIds(), c.id(t, "Toren")) {
			t.Fatalf("turn = %s of %s, want Brisa leading Toren's group", current(e), group(e))
		}
		c.mustEndPart(t, c.bia, e, "Brisa")
		c.mustMove(t, c.master, "Toren", 13, 7)
		c.wantWalk(t, c.caio, "Toren", 19, 19, false, false)
		c.wantNotCaught(t, "Toren")
	})
	// A mark of the end of a part ("<round>:<current>:end") follows the current combatant too. A part ends once in a turn,
	// so no second question shows it: the mark is read where it is kept.
	t.Run("the mark of a part's end follows the turn of the group", func(t *testing.T) {
		t.Parallel()
		c := greaseCave(t)
		c.passTo(t, c.zoneFight(t), "Pensantus")
		c.h.roller.queue(20)
		c.mustCastArea(t, c.ana, "Pensantus", greaseKey, slotOfLevel(1), at(7, 7), nil) // under the ogre
		c.toStartOf(t, "Goblin")
		c.emptyTheDice()
		c.h.roller.queue(20)
		ogreEnds(t, c)
		var mark string
		if err := c.h.pool.QueryRow(t.Context(), `SELECT hit_marks ->> $1 FROM spell_zones WHERE spell_key = $2`,
			c.id(t, "Ogro"), greaseKey).Scan(&mark); err != nil {
			t.Fatalf("read the mark of the ogre: %v", err)
		}
		if want := turnMark(c.get(t, c.master).GetRound(), c.id(t, "Goblin")) + ":end"; mark != want {
			t.Errorf("mark of the ogre = %q, want %q", mark, want)
		}
	})
	t.Run("the next group's turn in the same round asks again", func(t *testing.T) {
		t.Parallel()
		c, _, _ := webOverTheGoblin(t)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.emptyTheDice()
		c.h.roller.queue(20)
		c.mustMove(t, c.master, "Goblin", 20, 7)
		c.wantWebbed(t, "Goblin", false)
		round := c.get(t, c.master).GetRound()
		if _, err := c.endTurn(t, c.master, c.get(t, c.master), true); err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
		if got := c.get(t, c.master).GetRound(); got != round {
			t.Fatalf("round = %d, want %d still", got, round)
		}
		c.goblinOutAndIn(t)
		c.wantWebbed(t, "Goblin", true)
	})
}

// An auto-failed save of the start of the turn has a result, so it counts; only the areas of the cast that asked are
// marked; and a combat without a map counts the same.
func TestWebStartSaveCountsForItsOwnCast(t *testing.T) {
	t.Parallel()
	t.Run("auto-failed", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		if _, err := c.conditions(t, c.master, c.get(t, c.master), "Goblin", []string{"condition:paralyzed"}, true, false); err != nil {
			t.Fatalf("SetCombatantConditions() error = %v", err)
		}
		if res := c.answerStart(t, c.master, effectSaveInApp).GetResult(); res.GetD20() != 0 {
			t.Fatalf("the save rolled %v, want the failure with no die", res)
		}
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("a second web of another caster is not marked", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 5, []string{webKey}, func(a *armed) *charactersv1.Character {
			return a.caio.caster(t, a.campaignID, "Toren", "class:wizard", "race:human", 5, abilities(8, 14, 12, 16, 10),
				nil, []string{fireBolt}, []string{webKey}, []string{webKey})
		})
		c.zoneFight(t)
		c.mustCastArea(t, c.caio, "Toren", webKey, slotOfLevel(2), at(15, 7), nil) // nobody is in it
		c.passTo(t, c.get(t, c.master), "Pensantus")
		c.h.roller.queue(1)
		c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(20, 7), nil)
		c.toStartOf(t, "Goblin")
		c.emptyTheDice()
		c.answerStart(t, c.master, effectSaveFace(20))
		c.h.roller.queue(1, 1)
		c.mustMove(t, c.master, "Goblin", 15, 7) // out of the web that asked, into the other one
		if !slices.Contains(byLabel(t, c.get(t, c.master), "Goblin").GetConditions(), restrainedC) {
			t.Error("the web that asked nothing did not catch the goblin")
		}
	})
	t.Run("without a map", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 5, []string{webKey}, func(a *armed) *charactersv1.Character {
			return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
		})
		c.passTo(t, c.theatreZoneFight(t), "Pensantus")
		c.castListed(t, c.ana, "Pensantus", webKey, 2, "Goblin")
		c.wantWebbed(t, "Goblin", true)
		c.toStartOf(t, "Goblin")
		c.emptyTheDice()
		c.answerStart(t, c.master, effectSaveFace(20))
		c.mustSetMembers(t, webKey, c.members(t))
		c.mustSetMembers(t, webKey, c.members(t, "Goblin"))
		c.wantNotCaught(t, "Goblin")
	})
}

// A save closed with no result was not asked on the turn: the web catches the creature that comes back.
func TestWebStartSaveClosedWithNoResultCountsForNothing(t *testing.T) {
	t.Parallel()
	t.Run("skipped by the master", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveSkip)
		c.goblinOutAndIn(t)
		c.wantWebbed(t, "Goblin", true)
	})
	t.Run("moved out while it waits", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.goblinOutAndIn(t)
		c.wantWebbed(t, "Goblin", true)
	})
	t.Run("moved out while its d20 is held", func(t *testing.T) {
		t.Parallel()
		c := torenStart(t)
		c.giveCombatantDie(t, "Toren", c.get(t, c.master))
		c.answerStart(t, c.caio, effectSaveFace(2))
		c.torenOutAndIn(t)
		c.startSave(t, c.caio)
	})
}

// The undo of the answer brings back the catch and the count; an undo that brings the creature back to the web, or
// opens the question again, leaves the count as the rule says.
func TestWebStartSaveAndTheUndo(t *testing.T) {
	t.Parallel()
	t.Run("the undo of the answer asks again", func(t *testing.T) {
		t.Parallel()
		for _, face := range []int32{20, 1} { // the save made, which ends the catch, and failed
			c := goblinStart(t)
			newUndoWatch(t, c.armed).run(t, "the answer", nil, func() { c.answerStart(t, c.master, effectSaveFace(face)) })
			c.answerStart(t, c.master, effectSaveFace(20))
			c.goblinOutAndIn(t)
			c.wantNotCaught(t, "Goblin")
		}
	})
	t.Run("the undo of the move out after it", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.undoLast(t)
		c.wantWebbed(t, "Goblin", true)
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
	t.Run("the undo of the move out before it asks again", func(t *testing.T) {
		t.Parallel()
		c := goblinStart(t)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.undoLast(t)
		c.answerStart(t, c.master, effectSaveFace(20))
		c.goblinOutAndIn(t)
		c.wantNotCaught(t, "Goblin")
	})
}

// A creature the web already holds is not asked again at the start of its turn, and another web asks its own.
func TestWebStartSaveIsNotAskedOfACreatureTheWebHolds(t *testing.T) {
	t.Parallel()
	c := goblinStart(t)
	c.h.roller.queue(1)
	c.answerStart(t, c.master, effectSaveInApp)
	c.wantWebbed(t, "Goblin", true)
	c.toStartOf(t, "Goblin")
	if w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Fatalf("the held goblin is asked again: %v", w)
	}
	if n := c.count(t, `SELECT count(*) FROM combatant_states WHERE source_key = 'effect:web-restrained' AND combatant_id = $1`, c.id(t, "Goblin")); n != 1 {
		t.Errorf("effects that restrain the goblin = %d, want 1", n)
	}
	c.catalogEffect(t, c.get(t, c.master), webKey, "Goblin", "Ogro")
	c.toStartOf(t, "Goblin")
	c.startSave(t, c.master)
}
