package play

import (
	"fmt"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A walk that would cross a web ends on its first square, where the save is asked (RN-21, RN-37). Pensantus casts Web on
// columns 15 to 18 of the strip, with nobody inside, and Toren stands on (13,7).

func webWalkCave(t *testing.T) (*cave, *playv1.Encounter) {
	t.Helper()
	c := newCaveOf(t, 9, []string{webKey, thunderwave, mistyStep}, func(a *armed) *charactersv1.Character {
		return a.caio.caster(t, a.campaignID, "Toren", "class:cleric", "race:human", 7, abilities(14, 12, 14, 16, 10),
			[]string{maceKey}, []string{sacredFlame}, nil, []string{blessKey})
	})
	e := c.passTo(t, c.zoneFight(t), "Pensantus")
	c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(16, 7), nil)
	c.mustMove(t, c.master, "Toren", 13, 7)
	return c, e
}

// thinWeb leaves the web one column wide, on rows 7 and 8: what a push of 10 feet goes through.
func (c *cave) thinWeb(t *testing.T) {
	t.Helper()
	c.execSQL(t, `UPDATE spell_zones SET squares = $1`, zonedef.SquaresToJSON([]grid.Square{{Col: 15, Row: 7}, {Col: 15, Row: 8}}))
}

// walk is a move, whose answer says whether it stopped before the square asked.
func (c *cave) walk(t *testing.T, u *user, label string, col, row int32) bool {
	t.Helper()
	res, err := u.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), CombatantId: c.id(t, label), IdempotencyKey: newKey(), Col: col, Row: row,
	}))
	if err != nil {
		t.Fatalf("MoveCombatant(%s to %d,%d) error = %v", label, col, row, err)
	}
	return res.Msg.GetStoppedEarly()
}

// wantWalk checks where the walk left the creature, whether it was cut short and whether it holds a web.
func (c *cave) wantWalk(t *testing.T, u *user, label string, col, atCol int32, stopped, webbed bool) {
	t.Helper()
	if got := c.walk(t, u, label, col, 7); got != stopped {
		t.Errorf("%s to column %d: stopped early = %v, want %v", label, col, got, stopped)
	}
	if got := byLabel(t, c.get(t, c.master), label).GetCol(); got != atCol {
		t.Errorf("%s to column %d: stands on column %d, want %d", label, col, got, atCol)
	}
	c.wantWebbed(t, label, webbed)
}

func (c *cave) torenSave(t *testing.T) *playv1.ReactionWindow {
	t.Helper()
	return c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
}

func (c *cave) rollTorenSave(t *testing.T, face int32) {
	t.Helper()
	w := c.torenSave(t)
	if w == nil {
		t.Fatal("Toren's player is asked no save")
	}
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(face)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
}

func (c *cave) wantUsed(t *testing.T, label string, dft int32) {
	t.Helper()
	if got := byLabel(t, c.get(t, c.master), label).GetMovementUsedDft(); got != dft {
		t.Errorf("%s used %d tenths of a foot, want %d", label, got, dft)
	}
}

func TestWebStopsAPlayersWalkOnItsFirstSquare(t *testing.T) {
	t.Parallel()
	t.Run("passes and walks on", func(t *testing.T) {
		t.Parallel()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.passTo(t, e, "Toren")
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		c.wantUsed(t, "Toren", 150)
		c.rollTorenSave(t, 20)
		c.wantWalk(t, c.caio, "Toren", 16, 16, false, false) // a new move, from inside
		if c.torenSave(t) != nil {
			t.Error("Toren is asked again for walking out")
		}
		c.wantUsed(t, "Toren", 200)
	})
	t.Run("fails and is held", func(t *testing.T) {
		t.Parallel()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.passTo(t, e, "Toren")
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		c.rollTorenSave(t, 1)
		c.wantWebbed(t, "Toren", true)
		if _, err := c.move(t, c.caio, "Toren", 14, 7); err == nil {
			t.Error("the held creature walked")
		}
	})
	t.Run("undo", func(t *testing.T) {
		t.Parallel()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.passTo(t, e, "Toren")
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		c.undoLast(t)
		if got := byLabel(t, c.get(t, c.master), "Toren").GetCol(); got != 13 {
			t.Errorf("Toren after the undo stands on column %d, want 13", got)
		}
		c.wantUsed(t, "Toren", 0)
		if c.torenSave(t) != nil {
			t.Error("the save is still asked after the undo")
		}
		// Not rolled, it was not asked on the turn: the same walk stops and asks again.
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		if c.torenSave(t) == nil {
			t.Error("Toren is not asked again after the undo")
		}
	})
	// pushed has Toren stop on the web and be put back outside it before he answers.
	pushed := func(t *testing.T) *cave {
		t.Helper()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Toren"))
		c.passTo(t, e, "Toren")
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		c.mustMove(t, c.master, "Toren", 13, 7)
		if c.torenSave(t) != nil {
			t.Fatal("Toren left the web and is still asked")
		}
		return c
	}
	t.Run("pushed out before the answer and back", func(t *testing.T) {
		t.Parallel()
		c := pushed(t)
		c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
		if c.torenSave(t) == nil {
			t.Error("Toren is not asked again on coming back")
		}
	})
	t.Run("the undo of the push asks again", func(t *testing.T) {
		t.Parallel()
		c := pushed(t)
		c.undoLast(t)
		c.rollTorenSave(t, 1)
		c.wantWebbed(t, "Toren", true)
	})
}

// A non-player's save is rolled at once, in the change that moved it into the web: that move is not one the app undoes.
func TestAWalkThatAWebCaughtANonPlayerOnIsNotUndone(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.passTo(t, e, "Goblin")
	c.h.roller.queue(1)
	c.mustMove(t, c.master, "Goblin", 15, 7)
	c.wantWebbed(t, "Goblin", true)
	if got := c.log(t, c.master, c.get(t, c.master)).GetUndoableEventId(); got != "" {
		t.Errorf("the undoable event = %q, want none", got)
	}
}

// A readied move is a walk: it stops on the web too.
func TestWebStopsAReadiedMove(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	e = c.passTo(t, e, "Toren")
	c.mustReady(t, c.caio, &playv1.ReadyActionRequest{
		CampaignId: c.campaignID, EncounterId: e.GetId(), CombatantId: c.id(t, "Toren"), IdempotencyKey: newKey(),
		TriggerText: readyTrigger, Kind: playv1.ReadiedKind_READIED_KIND_MOVE,
	})
	e = c.mustEndTurn(t, c.master, e)
	c.mustFire(t, e, "Toren")
	c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
	if c.torenSave(t) == nil {
		t.Error("Toren's player is asked no save")
	}
}

func TestWebDoesNotStopAWalkThatEndsInside(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.passTo(t, e, "Toren")
	c.wantWalk(t, c.caio, "Toren", 16, 16, false, false)
	c.wantUsed(t, "Toren", 250)
	c.rollTorenSave(t, 1)
	c.wantWebbed(t, "Toren", true)
}

// Asked on this turn already, the creature crosses the same area without a stop (once on a turn).
func TestWebDoesNotStopWhoWasAskedOnThisTurn(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Toren"))
	c.passTo(t, e, "Toren")
	c.wantWalk(t, c.caio, "Toren", 17, 15, true, false)
	c.rollTorenSave(t, 20)
	c.wantWalk(t, c.caio, "Toren", 13, 13, false, false)
	c.wantWalk(t, c.caio, "Toren", 17, 17, false, false)
	if c.torenSave(t) != nil {
		t.Error("Toren is asked twice on one turn")
	}
}

// An ally held in the first square cannot be shared: the walk ends before the web, and nothing is asked.
func TestWebStopBacksUpBeforeATakenSquare(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.execSQL(t, `UPDATE combatants SET grid_col = 15, grid_row = 7 WHERE id = $1`, c.id(t, "Brisa"))
	c.passTo(t, e, "Toren")
	c.wantWalk(t, c.caio, "Toren", 17, 14, true, false)
	if c.torenSave(t) != nil {
		t.Error("Toren is asked a save outside the web")
	}
}

func TestWebStopsANonPlayerWalkOnItsTurn(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.execSQL(t, `UPDATE combatants SET speed_ft = 60 WHERE id = $1`, c.id(t, "Goblin"))
	c.passTo(t, e, "Goblin")
	c.h.roller.queue(1)
	c.wantWalk(t, c.master, "Goblin", 14, 15, true, true)
}

// A Large creature stops when any square of its space enters.
func TestWebStopsALargeCreaturesWalk(t *testing.T) {
	t.Parallel()
	c, e := webWalkCave(t)
	c.thinWeb(t)
	c.mustMove(t, c.master, "Pensantus", 3, 8)
	c.mustMove(t, c.master, "Toren", 5, 7)
	c.mustMove(t, c.master, "Ogro", 12, 7)
	c.passTo(t, e, "Ogro")
	c.h.roller.queue(20)
	c.wantWalk(t, c.master, "Ogro", 17, 14, true, false)
}

func TestWebStopsAMountWithItsRider(t *testing.T) {
	t.Parallel()
	mounted := func(t *testing.T) (*cave, *playv1.Encounter) {
		t.Helper()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.mustMove(t, c.master, "Pensantus", 3, 8)
		c.mustMove(t, c.master, "Toren", 5, 7)
		c.mustMove(t, c.master, "Ogro", 12, 7)
		c.sitOn(t, "Goblin", "Ogro")
		e = c.passTo(t, e, "Ogro")
		return c, e
	}
	t.Run("both asked", func(t *testing.T) {
		t.Parallel()
		c, _ := mounted(t)
		c.h.roller.queue(1, 1)
		c.wantWalk(t, c.master, "Ogro", 17, 14, true, true)
		c.wantWebbed(t, "Goblin", true)
	})
	t.Run("the rider alone is left to ask", func(t *testing.T) {
		t.Parallel()
		c, e := mounted(t)
		c.execSQL(t, `UPDATE spell_zones SET hit_marks = jsonb_build_object($1::text, $2::text)`,
			c.id(t, "Ogro"), fmt.Sprintf("%d:%s", e.GetRound(), e.GetCurrentCombatantId()))
		c.h.roller.queue(1)
		c.wantWalk(t, c.master, "Ogro", 17, 14, true, false)
		c.wantWebbed(t, "Goblin", true)
	})
}

// What is not a walk goes through and out, and nothing is asked. A shove is 5 feet and cannot cross a square, so it has
// no case here.
func TestWebAsksNothingOfWhatOnlyPassesThrough(t *testing.T) {
	t.Parallel()
	untouched := func(t *testing.T, c *cave, label string, col int32) {
		t.Helper()
		if got := byLabel(t, c.get(t, c.master), label).GetCol(); got != col {
			t.Fatalf("%s stands on column %d, want %d", label, got, col)
		}
		c.wantWebbed(t, label, false)
		for _, u := range []*user{c.ana, c.caio} {
			if c.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) != nil {
				t.Error("a save is asked")
			}
		}
	}
	t.Run("long jump", func(t *testing.T) {
		t.Parallel()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.execSQL(t, `UPDATE combatants SET jump_long_dft = 600 WHERE id = $1`, c.id(t, "Toren"))
		c.passTo(t, e, "Toren")
		c.mustMove(t, c.caio, "Toren", 17, 7, jumpTo(playv1.JumpKind_JUMP_KIND_LONG))
		untouched(t, c, "Toren", 17)
	})
	t.Run("push", func(t *testing.T) {
		t.Parallel()
		c, _ := webWalkCave(t)
		c.thinWeb(t)
		c.mustMove(t, c.master, "Pensantus", 13, 7)
		c.mustMove(t, c.master, "Toren", 5, 7)
		c.mustMove(t, c.master, "Goblin", 14, 7)
		c.nextTurnOf(t, "Pensantus")
		c.h.roller.queue(1, 1, 1)
		if _, err := c.castArea(t, c.ana, "Pensantus", thunderwave, slotOfLevel(1), nil, toward(1, 0)); err != nil {
			t.Fatalf("CastSpell(Thunderwave) error = %v", err)
		}
		untouched(t, c, "Goblin", 16)
	})
	t.Run("drag", func(t *testing.T) {
		t.Parallel()
		c, e := webWalkCave(t)
		c.thinWeb(t)
		c.execSQL(t, `UPDATE combatants SET grid_col = 15 WHERE id = $1`, c.id(t, "Toren"))
		c.execSQL(t, `UPDATE combatants SET grid_col = 14, grid_row = 7 WHERE id = $1`, c.id(t, "Goblin"))
		c.setConditions(t, c.get(t, c.master), "Goblin", "condition:grappled")
		c.execSQL(t, `INSERT INTO combat_holds (grappled_id, encounter_id, grappler_id, escape_dc, created_at) SELECT $1, encounter_id, $2, 10, now() FROM combatants WHERE id = $1`,
			c.id(t, "Goblin"), c.id(t, "Toren"))
		c.passTo(t, e, "Toren")
		c.mustMove(t, c.caio, "Toren", 17, 7)
		untouched(t, c, "Goblin", 16)
	})
	t.Run("teleport", func(t *testing.T) {
		t.Parallel()
		c, _ := webWalkCave(t)
		c.thinWeb(t)
		c.mustMove(t, c.master, "Toren", 5, 7)
		c.mustMove(t, c.master, "Pensantus", 13, 7)
		c.nextTurnOf(t, "Pensantus")
		if _, err := c.misty(t, c.ana, at(17, 7)); err != nil {
			t.Fatalf("CastSpell(Misty Step) error = %v", err)
		}
		untouched(t, c, "Pensantus", 17)
	})
	t.Run("the master's free walk", func(t *testing.T) {
		t.Parallel()
		c, _ := webWalkCave(t)
		c.thinWeb(t)
		if c.walk(t, c.master, "Toren", 17, 7) {
			t.Error("the master's move stopped early")
		}
		untouched(t, c, "Toren", 17)
	})
}

// Entangle does not let go, so it stops nobody.
func TestEntangleStopsNoWalk(t *testing.T) {
	t.Parallel()
	c := entangleCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", entangleKey, slotOfLevel(1), at(16, 7), nil)
	c.execSQL(t, `UPDATE combatants SET speed_ft = 200 WHERE id = $1`, c.id(t, "Goblin"))
	c.passTo(t, e, "Goblin")
	c.h.roller.queue(20)
	c.wantWalk(t, c.master, "Goblin", 13, 13, false, false)
}
