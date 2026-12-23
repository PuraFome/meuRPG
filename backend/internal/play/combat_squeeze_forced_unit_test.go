package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Forced movement and the teleport around a smaller space, over plain values (#973): no database.

// A shove stops at a shut door it would newly enter, and not at one already under the pushed space.
func TestSpaceSqueezeAShoveAndAShutDoor(t *testing.T) {
	t.Parallel()
	ogre := spaceFighter("ogre", "large", 4, 2)
	for name, tc := range map[string]struct {
		door    grid.Square
		blocked bool
	}{
		"under the ogre": {walkSq(5, 2), false},
		"newly entered":  {walkSq(6, 2), true},
	} {
		terrain := floorOf(10, 8)
		terrain.Doors = grid.NewDoorLayer(terrain.Grid)
		terrain.Doors.Set(tc.door.Col, tc.door.Row, grid.DoorClosed)
		got := pushBlocks(terrain, terrain, []playdb.Combatant{ogre}, ogre, combatViewer{master: true}, pushPlan{has: true, to: walkSq(5, 2)})
		if got.blocked != tc.blocked || got.reallyBlocked != tc.blocked {
			t.Errorf("%s: blocked %v really %v, want %v", name, got.blocked, got.reallyBlocked, tc.blocked)
		}
	}
}

// A teleport takes a whole free space only: a column, a square that does not let through or a shut door refuse it, the
// master told a wall and a player only that it is not available.
func TestSpaceSqueezeATeleportNeedsAWholeFreeSpace(t *testing.T) {
	t.Parallel()
	ogre := spaceFighter("ogre", "large", 0, 0)
	g := grid.Grid{Columns: 8, Rows: 8}
	cover, doors := grid.NewCoverLayer(g), grid.NewDoorLayer(g)
	cover.Set(5, 5, grid.CoverThreeQuarters)
	doors.Set(3, 5, grid.DoorClosed)
	f := &castFlow{caster: ogre, cs: []playdb.Combatant{ogre}, terrain: grid.Terrain{Grid: g, Cover: cover, Doors: doors}, v: combatViewer{master: true}}
	for name, sq := range map[string]grid.Square{"a column": walkSq(4, 4), "a shut door": walkSq(2, 4)} {
		wantBlockedBy(t, name, f.squareFree(sq), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_WALL_ON_SQUARE)
		p := *f
		p.v = combatViewer{}
		if err := p.squareFree(sq); err == nil || err.Error() != errUnavailable().Error() {
			t.Errorf("%s: a player is told %v", name, err)
		}
	}
	if err := f.squareFree(walkSq(0, 2)); err != nil {
		t.Errorf("a whole free space: %v", err)
	}
}

// A form that grows where it stands squeezes when only a smaller block holds it, and with no room at all stands whole.
func TestSpaceSqueezeAFormThatGrows(t *testing.T) {
	t.Parallel()
	bear := spaceFighter("bear", "large", 4, 2)
	for name, tc := range map[string]struct {
		walls []grid.Square
		want  bool
	}{
		"a smaller block": {[]grid.Square{walkSq(5, 2), walkSq(5, 3)}, true},
		"no room at all":  {[]grid.Square{walkSq(4, 2), walkSq(5, 2), walkSq(4, 3), walkSq(5, 3)}, false},
	} {
		got := standing([]playdb.Combatant{bear}, floorOf(10, 8, tc.walls...))[0]
		if squeezes(got) != tc.want {
			t.Errorf("%s: squeezes %v, want %v", name, squeezes(got), tc.want)
		}
	}
}
