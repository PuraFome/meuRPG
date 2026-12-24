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
