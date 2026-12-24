package play

import "testing"

// The ram on a creature of 2 x 2 squares (#973, #1636). These tests need the database (MEURPG_TEST_DATABASE_URL).

// The sphere stops before the whole space, the ogre makes one save however many of its squares are near, and it is
// listed once.
func TestTheRamOnABigCreatureAsksOneSave(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Ogro", 11, 7) // columns 11 and 12, rows 7 and 8
	c.h.roller.queue(5, 2, 3)
	c.mustMoveSphere(t, c.caio, 11, 7)
	c.wantSphereAt(t, 13, 7, false, true)
	c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Ogro")
	c.wantHP(t, "Ogro", 85)
	c.wantReasons(t, "zone_ram")
}

// A squeezing creature has disadvantage on the Dexterity save of the ram.
func TestASqueezingCreatureSavesAgainstTheRamWithDisadvantage(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Ogro", 11, 6) // the rock of row 6 leaves it squeezing on row 7
	ogre := c.who(t, c.master, "Ogro")
	if !ogre.GetSqueezed() || len(ogre.GetSqueezedSquares()) == 0 {
		t.Fatalf("the ogre does not squeeze: %v", ogre)
	}
	at := ogre.GetSqueezedSquares()[0]
	c.h.roller.queue(20, 5, 2, 3) // the lower d20 fails
	c.mustMoveSphere(t, c.caio, at.GetCol(), at.GetRow())
	c.wantHP(t, "Ogro", 85)
}

// A creature is near the sphere by any square of its space: here the far one, at the end of its turn, once.
func TestABigCreatureIsNearTheSphereByItsFarSquare(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Ogro", 14, 7) // columns 14 and 15; the sphere is at (16,7)
	c.passTo(t, c.get(t, c.master), "Ogro")
	c.h.roller.queue(5, 2, 3)
	c.endTurnNow(t, c.master)
	c.wantHP(t, "Ogro", 85)
	c.wantReasons(t, "zone_end")
}

// Squeezing gives disadvantage on the Dexterity save at the end of the turn near the sphere too.
func TestASqueezingCreatureSavesAtTheTurnEndWithDisadvantage(t *testing.T) {
	t.Parallel()
	c := ramFight(t)
	c.mustMove(t, c.master, "Ogro", 14, 6)
	if !c.who(t, c.master, "Ogro").GetSqueezed() {
		t.Fatal("the ogre does not squeeze")
	}
	c.passTo(t, c.get(t, c.master), "Ogro")
	c.h.roller.queue(20, 5, 2, 3) // the lower d20 fails
	c.endTurnNow(t, c.master)
	c.wantHP(t, "Ogro", 85)
}

// And on the save of a cast that lays an area under it: Grease.
func TestASqueezingCreatureSavesAgainstACastWithDisadvantage(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.passTo(t, c.zoneFight(t), "Pensantus")
	c.mustMove(t, c.master, "Ogro", 8, 6)
	if !c.who(t, c.master, "Ogro").GetSqueezed() {
		t.Fatal("the ogre does not squeeze")
	}
	c.h.roller.queue(20, 5)
	c.mustCastArea(t, c.ana, "Pensantus", greaseKey, slotOfLevel(1), at(9, 7), nil)
	if !c.isProne(t, "Ogro") {
		t.Error("the ogre is not prone: its save took the higher d20")
	}
}
