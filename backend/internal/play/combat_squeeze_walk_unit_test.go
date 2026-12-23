package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Walking and dropping into a smaller space, over plain values (#973): no database.

// walledRows is a 12 by 12 grid with walls on the two rows, from the column from to the column to.
func walledRows(from, to int, rows ...int) grid.Terrain {
	g := grid.Grid{Columns: 12, Rows: 12}
	walls := grid.NewLayer(g)
	for col := from; col <= to; col++ {
		for _, row := range rows {
			walls.Set(col, row, true)
		}
	}
	return grid.Terrain{Grid: g, Walls: walls}
}

// squeezeWalk is who's walk on the terrain, with plenty of movement left.
func squeezeWalk(t grid.Terrain, cs []playdb.Combatant, who playdb.Combatant, v combatViewer, to grid.Square) (*moveAttempt, playerPlan) {
	a, p := walkAttempt(cs, who, v, to)
	a.terrain, p.terrain = t, t
	p.mover = moverOf(who)
	p.mover.Side = sizeToGrid[who.Size].Side()
	p.leftDFt = 2000
	return a, p
}

// An Ogre walks through a corridor one square wide and out of it, each squeezed step 5 ft more.
func TestSpaceSqueezeAnOgreWalksThroughACorridor(t *testing.T) {
	t.Parallel()
	terrain := walledRows(3, 5, 4, 6)
	ogre := walker("ogre", "enemy", "large", 0, 5)
	for _, tc := range []struct {
		to   grid.Square
		cost int
	}{
		{walkSq(3, 5), 150 + 2*50}, // ends squeezed: two steps over the walls
		{walkSq(8, 5), 400 + 4*50}, // in and out: the steps to the columns 2 to 5
	} {
		a, p := squeezeWalk(terrain, []playdb.Combatant{ogre}, ogre, combatViewer{}, tc.to)
		if err := a.planWalk(p); err != nil {
			t.Fatalf("planWalk to %v: %v", tc.to, err)
		}
		if a.to != tc.to || a.cost != tc.cost {
			t.Errorf("walk to %v ends on %v and costs %d, want %d", tc.to, a.to, a.cost, tc.cost)
		}
	}
}

// A Hill Giant squeezes through a corridor two squares wide and is refused one square wide.
func TestSpaceSqueezeAHillGiantNeedsTwoSquares(t *testing.T) {
	t.Parallel()
	giant := walker("giant", "enemy", "huge", 0, 5)
	a, p := squeezeWalk(walledRows(4, 5, 4, 7), []playdb.Combatant{giant}, giant, combatViewer{}, walkSq(8, 5))
	if err := a.planWalk(p); err != nil || a.to != walkSq(8, 5) {
		t.Fatalf("two wide: ends on %v, %v", a.to, err)
	}
	a, p = squeezeWalk(walledRows(4, 5, 4, 6), []playdb.Combatant{giant}, giant, combatViewer{}, walkSq(8, 5))
	wantBlockedBy(t, "one wide", a.planWalk(p), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_MOVE_BLOCKED)
}

// A hidden creature in the corridor cuts the squeezed walk short of it.
func TestRN10_SpaceSqueezeAHiddenCreatureInTheCorridorStopsTheWalk(t *testing.T) {
	t.Parallel()
	ogre := walker("ogre", "enemy", "large", 0, 5)
	imp := walker("imp", "party", "medium", 5, 5)
	v := combatViewer{unseen: map[string]bool{"imp": true}}
	a, p := squeezeWalk(walledRows(3, 6, 4, 6), []playdb.Combatant{ogre, imp}, ogre, v, walkSq(8, 5))
	if err := a.planWalk(p); err != nil {
		t.Fatalf("planWalk: %v", err)
	}
	if !a.made.StoppedEarly || a.to != walkSq(3, 5) {
		t.Errorf("the walk ends on %v, stopped %v; want (3, 5), before the hidden creature", a.to, a.made.StoppedEarly)
	}
}

// The master's drop: half a wall fits squeezed, a full wall is refused, a creature is refused and named to him.
func TestSpaceSqueezeTheMastersDrop(t *testing.T) {
	t.Parallel()
	ogre := walker("ogre", "enemy", "large", 0, 0)
	mount, rider := walker("mount", "enemy", "large", 7, 7), walker("rider", "enemy", "medium", 7, 7)
	rider.MountedOnID = &mount.ID
	imp := walker("imp", "party", "small", 8, 8)
	cs := []playdb.Combatant{imp, ogre, mount, rider}
	g := grid.Grid{Columns: 12, Rows: 12}
	walls := grid.NewLayer(g)
	for _, sq := range []grid.Square{{Col: 4, Row: 3}, {Col: 4, Row: 4}, {Col: 9, Row: 3}, {Col: 9, Row: 4}, {Col: 10, Row: 3}, {Col: 10, Row: 4}} {
		walls.Set(sq.Col, sq.Row, true)
	}
	drop := func(col, row int32) error {
		a := &moveAttempt{cs: cs, target: ogre, terrain: grid.Terrain{Grid: g, Walls: walls}, col: col, row: row, v: combatViewer{master: true}}
		return a.mustHaveRoom()
	}
	if err := drop(3, 3); err != nil {
		t.Errorf("half over a wall: %v", err)
	}
	wantBlockedBy(t, "no block free", drop(9, 3), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_WALL_ON_SQUARE)
	blocked := wantBlockedBy(t, "over creatures", drop(7, 7), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED)
	if got, want := blocked.GetCombatantIds(), []string{"imp", "mount", "rider"}; !slices.Equal(got, want) {
		t.Errorf("combatant_ids = %v, want %v", got, want)
	}
	// A creature of one square dropped on the big one is refused without the list.
	a := &moveAttempt{cs: cs, target: imp, terrain: grid.Terrain{Grid: g}, col: 7, row: 7, v: combatViewer{master: true}}
	if got := wantBlockedBy(t, "one square", a.mustHaveRoom(), playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED).GetCombatantIds(); len(got) != 0 {
		t.Errorf("a one square creature is told %v", got)
	}
}

// A teleport and an automatic placement never choose a squeezed space.
func TestSpaceSqueezeIsNeverChosenByATeleportOrAPlacement(t *testing.T) {
	t.Parallel()
	terrain := walledRows(0, 11, 4, 6)
	ogre := walker("ogre", "enemy", "large", 0, 0)
	if roomAt(terrain, []playdb.Combatant{ogre}, ogre, walkSq(5, 5)) {
		t.Error("the corridor is room for a teleport")
	}
	p := newPlacement(walledRows(0, 11, 1, 3, 5, 7, 9, 11), nil, nil)
	if sq, ok := p.Next(2); ok {
		t.Errorf("placement chose %v in corridors one square wide", sq)
	}
}

// Opportunity reads the squares the mover holds: the wall side of its space is out of the reactor's reach.
func TestSpaceSqueezeOpportunityReadsTheHeldSquares(t *testing.T) {
	t.Parallel()
	terrain := walledRows(0, 11, 6)
	foe := []candidate{{who: walker("foe", "party", "medium", 4, 7), reachFt: 5}}
	ogre := grid.Space{At: walkSq(3, 5), Side: 2}
	if got := provokedBy(grid.Terrain{}, foe, ogre, walkSq(8, 5)); len(got) != 1 {
		t.Errorf("the whole space leaves its reach: %v", got)
	}
	if got := provokedBy(terrain, foe, ogre, walkSq(8, 5)); len(got) != 0 {
		t.Errorf("squeezed, it never was in reach: %v", got)
	}
}
