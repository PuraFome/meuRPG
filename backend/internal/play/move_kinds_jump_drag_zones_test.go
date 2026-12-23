package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The creature a long jump carries crosses no square, as its grappler crosses none, and enters the areas of the square it is
// set down on. These tests need the database (MEURPG_TEST_DATABASE_URL).

// columnsOnRow7 are the ends of the zone's squares on the row.
func columnsOnRow7(t *testing.T, z *playv1.SpellZone) (first, last int32) {
	t.Helper()
	var cols []int32
	for _, sq := range z.GetSquares() {
		if sq.GetRow() == 7 {
			cols = append(cols, sq.GetCol())
		}
	}
	if len(cols) == 0 {
		t.Fatalf("zone = %v, want squares on row 7", z)
	}
	return slices.Min(cols), slices.Max(cols)
}

// holdByTable puts Toren and the goblin on the squares and has Toren grapple it, with no walk that the areas would see.
func holdByTable(t *testing.T, c *cave, toren, goblin [2]int32) {
	t.Helper()
	for label, at := range map[string][2]int32{"Toren": toren, "Goblin": goblin, "Ogro": {3, 8}} {
		c.execSQL(t, `UPDATE combatants SET grid_col = $2, grid_row = $3 WHERE id = $1`, c.id(t, label), at[0], at[1])
	}
	c.setConditions(t, c.get(t, c.master), "Goblin", "condition:grappled")
	c.execSQL(t, `INSERT INTO combat_holds (grappled_id, encounter_id, grappler_id, escape_dc, created_at) SELECT $1, encounter_id, $2, 10, now() FROM combatants WHERE id = $1`,
		c.id(t, "Goblin"), c.id(t, "Toren"))
}

// Red: the jump ends in Spike Growth: neither the grappler nor the creature it sets down there takes damage.
func TestAJumpThatDragsIntoSpikesHurtsNobody(t *testing.T) {
	t.Parallel()
	c := spikeCave(t)
	c.castSpikes(t, 13, 7)
	first, _ := columnsOnRow7(t, c.oneZone(t, c.master, spikeGrowthKey))
	holdByTable(t, c, [2]int32{first - 1, 7}, [2]int32{first - 2, 7})
	c.withRunningStart(t, "Toren")
	if err := longJump(t, c, c.caio, first+1, 7); err != nil {
		t.Fatalf("the jump = %v", err)
	}
	if got := c.square(t, "Goblin"); got != [2]int32{first, 7} {
		t.Fatalf("the goblin on %v, want (%d, 7), in the spikes", got, first)
	}
	for _, label := range []string{"Toren", "Goblin"} {
		if got := c.spikeDamagesOf(t, label); len(got) != 0 {
			t.Errorf("%s: damages = %v, want none", label, got)
		}
	}
}

// The creature set down in Grease enters it and saves.
func TestACreatureAJumpSetsDownInGreaseSaves(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.castGrease(t, greaseOrigin)
	z := c.oneZone(t, c.master, greaseKey)
	_, last := columnsOnRow7(t, z)
	beside := int32(8)
	if zoneHas(z, last, beside) {
		beside = 6
	}
	c.passTo(t, c.get(t, c.master), "Toren")
	holdByTable(t, c, [2]int32{last, 7}, [2]int32{last, beside})
	c.execSQL(t, `UPDATE combatants SET grid_col = 12, grid_row = 12 WHERE id = $1`, c.id(t, "Pensantus")) // the caster stood where the jump lands
	c.h.roller.queue(2)                                                                                    // the goblin's Dexterity save: failed
	if err := longJump(t, c, c.caio, last+1, 7); err != nil {
		t.Fatalf("the jump = %v", err)
	}
	if got, want := c.zoneReasons(t, greaseKey), []string{"zone_enter"}; !slices.Equal(got, want) {
		t.Errorf("reasons = %v, want %v", got, want)
	}
	if !c.isProne(t, "Goblin") {
		t.Error("the goblin failed the save and is not prone")
	}
}
