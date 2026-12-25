package play

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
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
		return c, c.get(t, c.master)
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
