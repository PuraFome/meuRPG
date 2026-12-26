package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// Web lets go of who leaves it (RN-37): what the casting put on the creature, and the save it waits on, end with it.

const webHold = "effect:web-restrained"

// webbed says the creature carries anything of a web: the effect of the cast or the one of a catch.
func (c *cave) webbed(t *testing.T, label string) bool {
	t.Helper()
	w := byLabel(t, c.get(t, c.master), label)
	return cardOf(t, w, webSpell) != nil || cardOf(t, w, webHold) != nil
}

func (c *cave) wantWebbed(t *testing.T, label string, want bool) {
	t.Helper()
	got := byLabel(t, c.get(t, c.master), label)
	if c.webbed(t, label) != want || !want && slices.Contains(got.GetConditions(), restrainedC) {
		t.Fatalf("%s: webbed %v, conditions %v, want webbed = %v", label, c.webbed(t, label), got.GetConditions(), want)
	}
}

// leftLines are the positions in the master's log of the lines that say an effect ended because its creature left.
func (c *cave) leftLines(t *testing.T) []int {
	t.Helper()
	var out []int
	for i, en := range c.logEntries(t, c.master, c.get(t, c.master)) {
		if en.GetEffect().GetReason() == "left_area" {
			out = append(out, i)
		}
	}
	return out
}

func TestWebLetsGoOfWhoIsMovedOut(t *testing.T) {
	t.Parallel()
	c, _, held := webOverTheGoblin(t)
	c.wantWebbed(t, "Goblin", true)
	c.mustMove(t, c.master, "Goblin", 15, 7)
	c.wantWebbed(t, "Goblin", false)
	if got := c.zonesOf(t, webSpell); got != 1 {
		t.Fatalf("webs = %d, want the area kept", got)
	}
	if left := c.leftLines(t); len(left) != 1 {
		t.Fatalf("lines of the end = %v, want one", left)
	}
	c.undoLast(t)
	c.wantWebbed(t, "Goblin", true)
	if got := c.heldEffects(t, webSpell); got != held {
		t.Errorf("effects of the web after the undo = %d, want %d", got, held)
	}
	if left := c.leftLines(t); len(left) != 0 {
		t.Errorf("lines of the end after the undo = %v, want none", left)
	}
}

func (c *cave) zonesOf(t *testing.T, spell string) int {
	t.Helper()
	return len(zonesOf(c.get(t, c.master), spell))
}

// A step inside the area ends nothing and asks nothing anew.
func TestWebKeepsWhoStaysInside(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Goblin", 19, 8)
	c.wantWebbed(t, "Goblin", true)
	if left := c.leftLines(t); len(left) != 0 {
		t.Errorf("lines of the end = %v, want none", left)
	}
}

func TestWebClosesTheSaveItWaitsOnFromWhoLeaves(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Toren", 20, 8)
	if c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Fatal("Toren's player is asked no save: the test proves nothing")
	}
	c.mustMove(t, c.master, "Toren", 15, 7)
	if w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Fatalf("Toren left the web and is still asked: %v", w)
	}
	c.undoLast(t)
	if c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Error("the undo of the move did not ask the save again")
	}
}

func TestWebMovedOffTheCreatureLetsItGo(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	z := c.oneZone(t, c.master, webSpell)
	if _, err := c.moveZone(t, c.master, z.GetId(), 9, 7); err != nil {
		t.Fatalf("MoveSpellZone() error = %v", err)
	}
	c.wantWebbed(t, "Goblin", false)
	c.undoLast(t)
	c.wantWebbed(t, "Goblin", true)
}

// Out and back in: asked again at most once on a turn, and again on a later turn (RN-37).
func TestWebCatchesWhoComesBackAtMostOnceOnATurn(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.passTo(t, e, "Goblin")
	c.mustMove(t, c.master, "Goblin", 15, 7)
	c.h.roller.queue(1)
	c.mustMove(t, c.master, "Goblin", 20, 7)
	c.wantWebbed(t, "Goblin", true)
	c.mustMove(t, c.master, "Goblin", 15, 7)
	c.wantWebbed(t, "Goblin", false)
	c.h.roller.queue(1)
	c.mustMove(t, c.master, "Goblin", 20, 7)
	c.wantWebbed(t, "Goblin", false) // the same turn: not asked
	c.mustMove(t, c.master, "Goblin", 15, 7)
	c.nextTurnOf(t, "Goblin")
	c.h.roller.queue(1)
	c.mustMove(t, c.master, "Goblin", 20, 7)
	c.wantWebbed(t, "Goblin", true)
}

// Pushed out by Thunderwave, and teleported out by Misty Step, the creature is free.
func TestWebLetsGoOfWhoIsPushedOrTeleportedOut(t *testing.T) {
	t.Parallel()
	newWebCave := func(t *testing.T) (*cave, *playv1.Encounter) {
		t.Helper()
		c := newCaveOf(t, 5, []string{webSpell, thunderwave, mistyStep}, func(a *armed) *charactersv1.Character {
			return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
		})
		e := c.zoneFight(t)
		c.mustMove(t, c.master, "Pensantus", 17, 7)
		c.mustMove(t, c.master, "Goblin", 20, 5) // the south-east corner of the cube of columns 17 to 20, rows 2 to 5
		c.passTo(t, e, "Pensantus")
		c.h.roller.queue(1, 1, 1)
		c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(18, 3), nil)
		c.wantWebbed(t, "Goblin", true)
		c.nextTurnOf(t, "Pensantus")
		now := c.get(t, c.master)
		return c, now
	}
	t.Run("push", func(t *testing.T) {
		t.Parallel()
		c, _ := newWebCave(t)
		c.mustMove(t, c.master, "Pensantus", 20, 4)
		c.answerWeb(t, 20)
		c.h.roller.queue(1, 1, 1, 1, 1)
		if _, err := c.castArea(t, c.ana, "Pensantus", thunderwave, slotOfLevel(1), nil, toward(0, 1)); err != nil {
			t.Fatalf("CastSpell(Thunderwave) error = %v", err)
		}
		if got := byLabel(t, c.get(t, c.master), "Goblin").GetRow(); got != 7 {
			t.Fatalf("the goblin stands at row %d, want 7: pushed 10 feet", got)
		}
		c.wantWebbed(t, "Goblin", false)
	})
	t.Run("teleport", func(t *testing.T) {
		t.Parallel()
		c, _ := newWebCave(t)
		c.mustMove(t, c.master, "Pensantus", 18, 4)
		c.answerWeb(t, 1)
		c.wantWebbed(t, "Pensantus", true)
		if _, err := c.misty(t, c.ana, at(16, 7)); err != nil {
			t.Fatalf("CastSpell(Misty Step) error = %v", err)
		}
		c.wantWebbed(t, "Pensantus", false)
	})
}

// answerWeb rolls Pensantus's save against the web with the face.
func (c *cave) answerWeb(t *testing.T, face int32) {
	t.Helper()
	w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil {
		t.Fatal("Pensantus's player is asked no save")
	}
	if _, err := c.rollEffectSave(t, c.ana, c.get(t, c.master), w.GetId(), effectSaveFace(face)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

// A rider that falls off a mount and lands outside the area is free of it.
func TestWebLetsGoOfARiderThatFallsOutside(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	c.ride(t, "Goblin", "Ogro")
	m := authz.Membership{CampaignID: c.campaignID, UserID: c.master.id, Role: authz.RoleMaster}
	encounterID, goblin, ogre := c.get(t, c.master).GetId(), c.id(t, "Goblin"), c.id(t, "Ogro")
	_, err := c.h.svc.write(t.Context(), combatWrite{m: m, key: newKey(), kind: eventConditionsSet, encounterID: encounterID}, func(cx *combatTx) (any, error) {
		if _, err := cx.tx.Exec(t.Context(), `UPDATE combatants SET grid_col = 12, grid_row = 10 WHERE id = $1`, ogre); err != nil {
			return nil, err
		}
		cs, err := listCombatants(t.Context(), cx)
		if err != nil {
			return nil, err
		}
		rider, _ := combatantByID(cs, goblin)
		mount, _ := combatantByID(cs, ogre)
		return actionEvent{Round: cx.enc.Round}, c.h.svc.dropRider(t.Context(), cx, rider, mount, mountCauseMountProne)
	})
	if err != nil {
		t.Fatalf("drop the rider: %v", err)
	}
	c.wantWebbed(t, "Goblin", false)
}

// Shoved out of the web by a contest, the creature is free of it (SRD 5.1, Shove).
func TestWebLetsGoOfWhoIsShovedOut(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Goblin", 19, 7) // the west column of the web
	c.passTo(t, e, "Toren")
	c.mustMove(t, c.master, "Toren", 20, 7)
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(20)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	c.wantWebbed(t, "Goblin", true)
	x := &cx{armed: c.armed, e: c.get(t, c.master)}
	started := x.mustStart(t, c.caio, func(r *playv1.StartContestRequest) {
		r.Roll = faces(18)
		r.InitiatorId, r.TargetId, r.Purpose = c.id(t, "Toren"), c.id(t, "Goblin"), playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE
	})
	view := x.mustRespond(t, c.master, started.GetContest().GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, 2).GetContest()
	x.mustShove(t, c.caio, view.GetId(), playv1.ShoveOutcome_SHOVE_OUTCOME_PUSH)
	if got := byLabel(t, c.get(t, c.master), "Goblin").GetCol(); got != 18 {
		t.Fatalf("the goblin stands at column %d, want 18: pushed out of the web", got)
	}
	c.wantWebbed(t, "Goblin", false)
}

// A rider that dismounts onto a square outside the web is free of it (SRD 5.1, Mounting and Dismounting).
func TestWebLetsGoOfARiderThatDismountsOutside(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.passTo(t, e, "Goblin")
	c.execSQL(t, `UPDATE combatants SET grid_col = 19, grid_row = 7 WHERE id = ANY($1)`, []string{c.id(t, "Goblin"), c.id(t, "Ogro")})
	c.ride(t, "Goblin", "Ogro")
	if _, err := c.dismountAs(t, c.master, "Goblin", 18, 7); err != nil {
		t.Fatalf("DismountCombatant() error = %v", err)
	}
	c.wantWebbed(t, "Goblin", false)
}

// The line of the end names a creature the whole table sees, and still only the master and its own player read it (RN-10).
func TestWebLeftLineIsTheMastersAndTheLeaversPlayers(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	c.mustMove(t, c.master, "Toren", 20, 8)
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	c.mustMove(t, c.master, "Toren", 15, 7)
	for _, who := range []struct {
		u    *user
		want bool
	}{{c.master, true}, {c.caio, true}, {c.ana, false}, {c.bia, false}} {
		got := slices.ContainsFunc(c.logEntries(t, who.u, c.get(t, who.u)), func(en *playv1.CombatLogEntry) bool {
			return en.GetEffect().GetReason() == "left_area"
		})
		if got != who.want {
			t.Errorf("%s reads the line of the end = %v, want %v", who.u.id, got, who.want)
		}
	}
}

// Without a map, the creature the master takes off the list is free, and the undo of the edit holds it again.
func TestWebWithoutAMapLetsGoOfWhoIsTakenOffTheList(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
		return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
	})
	c.passTo(t, c.theatreZoneFight(t), "Pensantus")
	c.castListed(t, c.ana, "Pensantus", webSpell, 2, "Goblin")
	c.wantWebbed(t, "Goblin", true)
	c.mustSetMembers(t, webSpell, c.members(t))
	c.wantWebbed(t, "Goblin", false)
	c.undoLast(t)
	c.wantWebbed(t, "Goblin", true)
}

// Entangle holds until the spell ends or the creature frees itself: who is dragged out of it stays restrained.
func TestEntangleKeepsWhoIsMovedOut(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	c.entangleFight(t)
	c.h.roller.queue(5)
	c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(18, 3), nil)
	c.mustMove(t, c.master, "Ogro", 13, 7)
	ogre := byLabel(t, c.get(t, c.master), "Ogro")
	if cardOf(t, ogre, entangleFx) == nil || !slices.Contains(ogre.GetConditions(), restrainedC) {
		t.Errorf("the ogre = %v, want it restrained still", ogre)
	}
}

// An opportunity attack that drops the mover to 0 hit points puts it back where it left the reach (SRD 5.1): outside the
// web it walked into, so it is free of it.
func TestWebLetsGoOfTheMoverAnOpportunityAttackPutsBack(t *testing.T) {
	t.Parallel()
	c, e, _ := webOverTheGoblin(t)
	c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, "Goblin"))
	c.mustMove(t, c.master, "Goblin", 18, 7)
	c.mustMove(t, c.master, "Toren", 17, 7)
	c.passTo(t, e, "Goblin")
	c.h.roller.queue(1) // the goblin fails when it walks back in
	c.moveOffering(t, "Goblin", 19, 7)
	c.wantWebbed(t, "Goblin", true)
	offers := c.offersOf(t, c.caio)
	if len(offers) != 1 {
		t.Fatalf("Toren's player's offers = %v, want one", offers)
	}
	res, err := c.offerAttack(t, c.caio, "Toren", offers[0].GetAttacks()[0].GetKey(), "Goblin", offers[0].GetId(), func(r *playv1.RollAttackRequest) { // advantage: the goblin is restrained
		r.Roll, r.D20Faces = nil, []int32{15, 15}
	})
	if err != nil || res.GetPendingDamage() == nil {
		t.Fatalf("Toren's opportunity attack = (%v, %v), want a hit", res, err)
	}
	if _, err := c.damage(t, c.caio, c.get(t, c.master), res.GetPendingDamage().GetId(), typedDamage(8)); err != nil {
		t.Fatalf("RollDamage() error = %v", err)
	}
	if got := c.square(t, "Goblin"); got != [2]int32{18, 7} {
		t.Fatalf("the goblin stands on %v, want it put back on 18,7", got)
	}
	c.wantWebbed(t, "Goblin", false)
	c.undoLast(t)
	c.wantWebbed(t, "Goblin", true)
}

// A rider held by the square of its mount that is in the web is outside it once the master removes the mount.
func TestWebLetsGoOfARiderWhoseMountIsRemoved(t *testing.T) {
	t.Parallel()
	c, _, _ := webOverTheGoblin(t)
	c.execSQL(t, `UPDATE combatants SET grid_col = 18, grid_row = 7 WHERE id = ANY($1)`, []string{c.id(t, "Goblin"), c.id(t, "Ogro")})
	c.ride(t, "Goblin", "Ogro")
	c.wantWebbed(t, "Goblin", true)
	if _, err := c.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, "Ogro"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(Ogro) error = %v", err)
	}
	c.wantWebbed(t, "Goblin", false)
}

// A creature that crosses a corner of the web in one move and ends outside is not caught: no save, no line, and it is
// still to be caught on this turn.
func TestWebDoesNotCatchWhoCrossesIt(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"Toren", "Goblin"} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			crossTheWeb(t, label)
		})
	}
}

// crossTheWeb has the master walk the creature over the north-west corner of the web, and then moves it into the web.
func crossTheWeb(t *testing.T, label string) {
	t.Helper()
	c, e, _ := webOverTheGoblin(t)
	if label == "Goblin" { // the one the cast caught stands aside
		c.mustMove(t, c.master, "Goblin", 15, 7)
	}
	c.nextTurnOf(t, "Toren")
	c.mustMove(t, c.master, label, 18, 7)
	lines := len(c.zoneLines(t, c.master, webSpell))
	// The master's free walk: a walk of the creature itself would stop on the first square of the web.
	if label == "Goblin" {
		c.nextTurnOf(t, "Brisa")
	}
	if _, err := c.move(t, c.master, label, 20, 5); err != nil {
		t.Fatalf("MoveCombatant(%s) across the web, from %v: %v", label, e.GetId(), err)
	}
	c.wantWebbed(t, label, false)
	if w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
		t.Errorf("a save waits after the crossing: %v", w)
	}
	if got := len(c.zoneLines(t, c.master, webSpell)); got != lines {
		t.Errorf("lines of the web after the crossing = %d, want %d", got, lines)
	}
	c.h.roller.queue(1)
	c.mustMove(t, c.master, label, 20, 8)
	if label == "Goblin" {
		c.wantWebbed(t, label, true)
	} else if c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
		t.Error("Toren is not asked when he ends a move inside, on the turn he crossed")
	}
}

// Only the area left behind lets go: the web of another caster and an entangle keep what they hold.
func TestWebLetsGoOfItsOwnHoldAlone(t *testing.T) {
	t.Parallel()
	t.Run("two webs", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
			return a.caio.caster(t, a.campaignID, "Toren", "class:wizard", "race:human", 3, abilities(10, 12, 14, 16, 10),
				nil, nil, []string{webSpell}, []string{webSpell})
		})
		e := c.zoneFight(t)
		c.mustMove(t, c.master, "Toren", 12, 8)
		c.passTo(t, e, "Toren")
		c.h.roller.queue(1)
		c.mustCastArea(t, c.caio, "Toren", webSpell, slotOfLevel(2), at(19, 7), nil) // columns 18 to 21
		c.passTo(t, e, "Pensantus")
		c.h.roller.queue(1)
		c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil) // columns 19 to 22
		// Pensantus's web holds it now. Out of Toren's alone it stays held; out of the one that holds, it is free.
		c.mustMove(t, c.master, "Goblin", 22, 7)
		c.wantWebbed(t, "Goblin", true)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		c.wantWebbed(t, "Goblin", false)
	})
	t.Run("web and entangle", func(t *testing.T) {
		t.Parallel()
		c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
			return a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 3, abilities(12, 12, 14, 16, 10),
				nil, nil, nil, []string{entangleKey})
		})
		e := c.passTo(t, c.zoneFight(t), "Toren")
		c.h.roller.queue(1)
		c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(20, 7), nil)
		c.passTo(t, e, "Pensantus")
		c.h.roller.queue(1)
		c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil)
		c.mustMove(t, c.master, "Goblin", 15, 7)
		goblin := byLabel(t, c.get(t, c.master), "Goblin")
		if c.webbed(t, "Goblin") || cardOf(t, goblin, entangleFx) == nil || !slices.Contains(goblin.GetConditions(), restrainedC) {
			t.Errorf("the goblin = %v, want the web gone and the entangle kept", goblin)
		}
	})
}

// A teleport held for a Counterspell that lets it through takes the creature out of the web all the same.
func TestWebLetsGoAfterAHeldCastGoesOff(t *testing.T) {
	t.Parallel()
	c := newCaveOf(t, 5, []string{webSpell, mistyStep}, func(a *armed) *charactersv1.Character {
		return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
	})
	e := c.zoneFight(t)
	c.h.roller.queue(1)
	c.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count = mageKey, 1 })
	c.mustMove(t, c.master, "Mago", 12, 8)
	if _, err := c.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), CombatantId: c.id(t, "Mago"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("SetCombatantHidden(Mago) error = %v", err)
	}
	c.passTo(t, c.get(t, c.master), "Pensantus")
	c.h.roller.queue(1)
	c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil)
	for _, w := range c.windows(t, c.master) { // the mage lets the web be cast
		if w.GetKind() == playv1.ReactionKind_REACTION_KIND_COUNTERSPELL {
			c.mustAnswer(t, c.master, e, w.GetId(), passAnswer)
		}
	}
	c.mustMove(t, c.master, "Pensantus", 20, 8)
	c.answerWeb(t, 1)
	c.wantWebbed(t, "Pensantus", true)
	c.nextTurnOf(t, "Pensantus")
	if _, err := c.misty(t, c.ana, at(16, 8)); err != nil {
		t.Fatalf("CastSpell(Misty Step) error = %v", err)
	}
	w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if w == nil {
		t.Fatal("the cast is not held: the test proves nothing")
	}
	c.mustAnswer(t, c.master, e, w.GetId(), passAnswer)
	c.wantWebbed(t, "Pensantus", false)
}

// Who is told that a creature walked out of a web, and that the undo put it back: the players who see it, under fog.
func TestWebTellsWhoReadsTheCreatureItLetsGo(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		hidden bool
		told   string
	}{
		"a creature one player sees": {told: "ana"},
		"a hidden creature":          {hidden: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFogCaveWith(t, newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
				return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
			}))
			f.fight(t)
			f.stage(t)
			f.passTo(t, f.get(t, f.master), "Pensantus")
			f.h.roller.queue(1) // the captain fails
			f.mustCastArea(t, f.ana, "Pensantus", webSpell, slotOfLevel(2), at(17, 6), nil)
			f.wantWebbed(t, "Capitão Goblin", true)
			if tc.hidden {
				f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, "Capitão Goblin"))
			}
			f.wantHints(t, 1, tc.told, func() { f.mustMove(t, f.master, "Capitão Goblin", 17, 9) })
			f.wantWebbed(t, "Capitão Goblin", false)
			f.wantHints(t, 1, tc.told, func() { f.mustUndo(t, f.get(t, f.master)) })
			f.wantWebbed(t, "Capitão Goblin", true)
		})
	}
}

// Restrained by another source too, or marked by the master, stays on who leaves the web; Prone that an effect gives holds.
func TestWebLeavesWhatAnotherSourceGives(t *testing.T) {
	t.Parallel()
	for name, give := range map[string]func(t *testing.T, c *cave, e *playv1.Encounter){
		"another effect": func(t *testing.T, c *cave, e *playv1.Encounter) {
			t.Helper()
			c.giveByEffect(t, e, restrainedCondition, "Goblin")
		},
		"the master's mark": func(t *testing.T, c *cave, e *playv1.Encounter) {
			t.Helper()
			c.setConditions(t, e, "Goblin", restrainedCondition)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCaveOf(t, 5, []string{webSpell}, func(a *armed) *charactersv1.Character {
				return a.caio.druidBarbarian(t, a.campaignID, []string{moonbeamKey})
			})
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			give(t, c, c.get(t, c.master))
			c.giveByEffect(t, c.get(t, c.master), contestrule.CondProne, "Goblin")
			c.h.roller.queue(1) // the goblin fails
			c.mustCastArea(t, c.ana, "Pensantus", webSpell, slotOfLevel(2), at(20, 7), nil)
			c.wantWebbed(t, "Goblin", true)
			c.mustMove(t, c.master, "Goblin", 15, 7)
			if c.webbed(t, "Goblin") {
				t.Fatal("the goblin is still webbed")
			}
			c.wantHas(t, "out of the web", "Goblin", restrainedCondition, true)
			c.undoLast(t)
			c.wantWebbed(t, "Goblin", true)
			c.wantHas(t, "after the undo", "Goblin", restrainedCondition, true)
			c.mustMove(t, c.master, "Goblin", 15, 7)
			c.wantHas(t, "out of the web again", "Goblin", restrainedCondition, true)
			c.passTo(t, e, "Goblin")
			_, err := c.standUp(t, c.master, c.get(t, c.master), "Goblin")
			wantBlockedBy(t, "StandUp while an effect keeps it prone", err, blockedCantStandUp)
		})
	}
}
