package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The ram of the Flaming Sphere (SRD 5.1): moving it into a creature stops it before the creature, which saves at once.
// These tests need the database (MEURPG_TEST_DATABASE_URL). The helpers are in zones_sphere_move_test.go; the sphere
// starts at (16,7) unless said, and row 7 is open.

// ramFight is sphereAt(16) with Pensantus out of the way at (1,8).
func ramFight(t *testing.T) *cave {
	t.Helper()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Pensantus", 1, 8)
	return c
}

func (c *cave) wantReasons(t *testing.T, reasons ...string) {
	t.Helper()
	if got := c.zoneReasons(t, flamingSphereKey); !slices.Equal(got, reasons) {
		t.Errorf("reasons = %v, want %v", got, reasons)
	}
}

// The sphere stops on the last free square before the creature, which saves at once: 2d6, half on a pass. The end of
// that creature's turn near it asks again.
func TestTheSphereRamsACreature(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		face int
		hp   int32
	}{"failed save": {5, 85}, "passed save": {20, 88}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := ramFight(t)
			c.mustMove(t, c.master, "Goblin", 11, 7)
			c.h.roller.queue(tt.face, 2, 3)
			c.mustMoveSphere(t, c.caio, 11, 7)
			c.wantSphereAt(t, 12, 7, false, true)
			c.wantNearSquares(t, corridorAround(12))
			c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Goblin")
			c.wantHP(t, "Goblin", tt.hp)
			c.wantReasons(t, "zone_ram")
			c.passTo(t, c.get(t, c.master), "Goblin")
			c.h.roller.queue(5, 2, 3)
			c.endTurnNow(t, c.master)
			c.wantHP(t, "Goblin", tt.hp-5)
			c.wantReasons(t, "zone_ram", "zone_end")
		})
	}
}

// Range is measured to the picked square, not to where the sphere stops.
func TestTheRamsRangeIsToThePickedSquare(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Goblin", 9, 7) // the stop, (10,7), would be 30 feet
	_, err := c.moveSphere(t, c.caio, 9, 7)
	if b := wantBlockedBy(t, "a creature 35 feet away", err, outOfReach); b.GetMissingFt() != 5 {
		t.Errorf("missing_ft = %d, want 5", b.GetMissingFt())
	}
	c.wantSphereAt(t, 16, 7, false, false)
	c.wantHP(t, "Goblin", 90)
}

// Squares with a creature the caster's player sees are skipped backwards; one with a creature they do not see counts as
// free. The creatures on the way are not hit.
func TestTheSphereStopsOnTheLastFreeSquare(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		ogre   int32
		hidden bool
		stop   int32
	}{
		"Pensantus before the goblin": {0, false, 13},
		"two creatures before it":     {13, false, 15}, // the ogre holds columns 13 and 14
		"a hidden creature before it": {13, true, 13},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := sphereAt(t, 16) // Pensantus at (12,7)
			c.mustMove(t, c.master, "Goblin", 11, 7)
			if tt.ogre != 0 {
				c.mustMove(t, c.master, "Ogro", tt.ogre, 7)
			}
			if tt.hidden {
				c.hide(t, "Ogro")
			}
			c.h.roller.queue(5, 2, 3)
			c.mustMoveSphere(t, c.caio, 11, 7)
			c.wantSphereAt(t, tt.stop, 7, false, true)
			c.wantHP(t, "Goblin", 85)
			c.wantHP(t, "Ogro", 90)
			c.wantReasons(t, "zone_ram")
			if w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
				t.Errorf("Pensantus, on the way, is asked: %v", w)
			}
		})
	}
}

// Already beside the creature, the sphere stays, hits it and spends the bonus action.
func TestTheSphereRamsFromBesideTheCreature(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 10)
	c.mustMove(t, c.master, "Goblin", 11, 7)
	c.h.roller.queue(5, 2, 3)
	c.mustMoveSphere(t, c.caio, 11, 7)
	c.wantSphereAt(t, 10, 7, false, true)
	c.wantHP(t, "Goblin", 85)
	c.wantReasons(t, "zone_ram")
}

// A creature on the way that was not picked is neither hit nor a stop, and a defeated one is no target.
func TestTheSphereHitsOnlyThePickedCreature(t *testing.T) {
	t.Parallel()
	t.Run("on the way", func(t *testing.T) {
		t.Parallel()
		c := sphereAt(t, 16)
		c.mustMove(t, c.master, "Goblin", 14, 7)
		c.mustMoveSphere(t, c.caio, 11, 7)
		c.wantSphereAt(t, 11, 7, false, true)
		c.wantHP(t, "Goblin", 90)
		c.wantReasons(t)
		if w := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
			t.Errorf("Pensantus, on the way, is asked: %v", w)
		}
	})
	t.Run("defeated", func(t *testing.T) {
		t.Parallel()
		c := sphereAt(t, 16)
		c.mustMove(t, c.master, "Ogro", 10, 7) // columns 10 and 11: it holds the square picked, and not Pensantus's
		c.execSQL(t, `UPDATE combatants SET defeated = true, hp_current = 0 WHERE id = $1`, c.id(t, "Ogro"))
		wantPreview(t, c.mustPreviewMove(t, c.caio, 11, 7, false), previewWant{col: 11, row: 7, distance: 25})
		c.mustMoveSphere(t, c.caio, 11, 7)
		c.wantSphereAt(t, 11, 7, false, true)
		c.wantReasons(t)
	})
}

// The caster can be rammed, past a creature on the way. The ram has its own mark: the end of the same turn asks again.
func TestTheSphereRamsItsCaster(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 9) // the ogre at (7,7) is on the way to Toren at (5,7)
	c.mustMoveSphere(t, c.caio, 5, 7)
	c.wantSphereAt(t, 6, 7, false, true)
	w := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if w == nil || w.GetEffectSave().GetZoneReason() != "zone_ram" {
		t.Fatalf("Toren's question = %v, want the save of the ram", w)
	}
	c.h.roller.queue(2, 3)
	if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), w.GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	if _, err := c.endTurnRaw(t, c.caio, c.get(t, c.master), true); err != nil { // endTurn would skip the question
		t.Fatalf("EndTurn() error = %v", err)
	}
	again := c.windowOf(t, c.caio, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE)
	if again == nil || again.GetEffectSave().GetZoneReason() != "zone_end" {
		t.Errorf("Toren's question at the turn end = %v, want zone_end", again)
	}
}

// The master's card move onto a creature's square rams too, past walls and range, on any turn, and costs nothing.
func TestTheCardsMoveOfTheSphereRams(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.passTo(t, c.get(t, c.master), "Pensantus")
	c.mustMove(t, c.master, "Ogro", 18, 7) // off (8,7)
	c.mustMove(t, c.master, "Goblin", 8, 7)
	c.terrain.addWalls(wsq(13, 7), wsq(13, 8))
	c.h.roller.queue(5, 2, 3)
	c.mustMoveSphere(t, c.master, 8, 7)
	c.wantSphereAt(t, 9, 7, false, false)
	c.wantHP(t, "Goblin", 85)
	c.wantReasons(t, "zone_ram")
}

// The undo of a ram with the save made: the place, the near squares, the bonus action, the hit points, the line and the
// mark go back.
func TestUndoOfARam(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Goblin", 11, 7)
	w := newUndoWatch(t, c.armed)
	w.run(t, "a ram of the sphere", nil, func() {
		c.h.roller.queue(5, 2, 3)
		c.mustMoveSphere(t, c.caio, 11, 7)
	})
	c.wantSphereAt(t, 16, 7, false, false)
	c.wantNearSquares(t, atSixteen())
	c.wantHP(t, "Goblin", 90)
	c.wantReasons(t)
	c.h.roller.queue(5, 2, 3) // the mark went back: the same ram hits again
	c.mustMoveSphere(t, c.caio, 11, 7)
	c.wantHP(t, "Goblin", 85)
}

// The undo of a ram of a player's character closes the question it opened.
func TestUndoOfARamClosesTheQuestion(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	w := newUndoWatch(t, c.armed)
	w.run(t, "a ram of a player's character", nil, func() {
		c.mustMoveSphere(t, c.caio, 12, 7) // Pensantus
		if c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE) == nil {
			t.Fatal("Pensantus's player is not asked the save of the ram")
		}
	})
	c.wantSphereAt(t, 16, 7, false, false)
	if q := c.windowOf(t, c.ana, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); q != nil {
		t.Errorf("the question of the undone ram is still open: %v", q)
	}
}

// Every ram hits: the master who confirms a second bonus action, and the card, hit again a creature hit on the turn.
func TestASecondRamOnTheTurnHitsAgain(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Goblin", 11, 7)
	ram := func(hp int32, u *user, edit ...func(*playv1.MoveSpellZoneRequest)) {
		t.Helper()
		c.h.roller.queue(5, 2, 3)
		c.mustMoveSphere(t, u, 11, 7, edit...)
		c.wantHP(t, "Goblin", hp)
	}
	ram(85, c.caio)
	ram(80, c.master, byCaster(ruleBonusUsed))
	ram(75, c.master)
	c.wantReasons(t, "zone_ram", "zone_ram", "zone_ram")
}

// The concentration a ram threatens on a creature the caster's player does not see is the master's alone: no player
// waits for it, and the combat goes on. On one they see it holds the turn.
func TestTheConcentrationOfARammedCreatureHoldsOnlyWhenSeen(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct{ hidden, npcs bool }{
		"seen": {}, "hidden": {hidden: true}, "seen by an NPC's sphere": {npcs: true}, "hidden, an NPC's sphere": {hidden: true, npcs: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := ramFight(t)
			c.mustMove(t, c.master, "Goblin", 11, 7)
			c.concentrate(t, "Goblin", "spell:invisibility")
			mover := c.caio
			if tt.npcs {
				mover = c.master
				if _, err := c.h.pool.Exec(t.Context(), `UPDATE spell_zones SET owner_id = $2 WHERE id = $1`, c.sphereID(t), c.id(t, "Ogro")); err != nil {
					t.Fatalf("give the sphere to the ogre: %v", err)
				}
			}
			if tt.hidden {
				c.hide(t, "Goblin")
			}
			c.h.roller.queue(5, 2, 3)
			c.mustMoveSphere(t, mover, 11, 7)
			w := c.windowOf(t, c.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
			if w == nil || w.GetHoldsNothing() != tt.hidden {
				t.Fatalf("the master's window = %v, want the concentration, holding nothing = %v", w, tt.hidden)
			}
			c.wantWait(t, "after the ram", !tt.hidden)
		})
	}
}

// concentrate makes an NPC hold the concentration of a spell.
func (c *cave) concentrate(t *testing.T, label, spell string) {
	t.Helper()
	if _, err := c.h.pool.Exec(t.Context(), `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, c.id(t, label), spell); err != nil {
		t.Fatalf("give %s the concentration of %s: %v", label, spell, err)
	}
}

// Without a map the undo of a ram puts back who is near, the bonus action and the hit points.
func TestUndoOfARamWithoutAMap(t *testing.T) {
	t.Parallel()
	c := theatreSphere(t)
	w := newUndoWatch(t, c.armed)
	w.run(t, "a ram without a map", nil, func() { c.moveTheatreSphere(t, "Goblin") })
	c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Ogro")
	c.wantHP(t, "Goblin", 90)
	c.moveTheatreSphere(t, "Goblin") // the mark went back
	c.wantHP(t, "Goblin", 80)
}
