package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A running fight with a creature of 2 x 2 squares (#973) in a space it does not fit: over a wall, over another
// creature or past the edge of the map. It stays there and the fight goes on. These tests need the database. The
// creature is put by SQL.

// putLarge makes the combatant Large with its stored square on (col, row).
func (c *cave) putLarge(t *testing.T, label string, col, row int32) {
	t.Helper()
	c.execSQL(t, `UPDATE combatants SET size = 'large', grid_col = $2, grid_row = $3 WHERE id = $1`, c.id(t, label), col, row)
}

// openFloor is every square of the cave's 24 x 16 as floor.
func openFloor() onlyFloor {
	var out onlyFloor
	for row := range 16 {
		for col := range 24 {
			out = append(out, grid.Square{Col: col, Row: row})
		}
	}
	return out
}

// largeBrisaAttacksAndCasts has Brisa attack Goblin 1 on one turn and cast on it on the next, passing both.
func (c *cave) largeBrisaAttacksAndCasts(t *testing.T, e *playv1.Encounter) {
	t.Helper()
	c.passTo(t, e, "Brisa")
	if tg := targetOf(c.mustOptions(t, c.bia, c.get(t, c.bia), "Brisa"), maceKey, "Goblin 1"); tg == nil || tg.GetDistanceFt() != 5 || tg.GetTooFar() {
		t.Fatalf("Goblin 1 in Brisa's targets = %v, want 5 ft and in reach", tg)
	}
	hit := c.mustAttack(t, c.bia, c.get(t, c.bia), "Brisa", maceKey, "Goblin 1", d20(2))
	if got := hit.GetRoll().GetOutcome(); got != playv1.AttackOutcome_ATTACK_OUTCOME_MISS {
		t.Errorf("the attack with a 2 = %v, want a miss", got)
	}
	c.mustEndTurn(t, c.bia, c.get(t, c.bia))
	if got := c.get(t, c.master).GetCurrentCombatantId(); got == c.id(t, "Brisa") {
		t.Error("the turn is still Brisa's after she passed it")
	}

	c.passTo(t, e, "Brisa")
	c.h.roller.queue(20)
	cast := c.mustCast(t, c.bia, e, "Brisa", sacredFlame, nil, c.at(t, "Goblin 1"), noCastRoll)
	if sv := cast.GetCast().GetTargets()[0].GetSave(); sv.GetOutcome() != playv1.SaveOutcome_SAVE_OUTCOME_SAVED || sv.GetDc() != 13 {
		t.Errorf("Goblin 1's save against her Sacred Flame = %v, want saved against DC 13", sv)
	}
	c.mustEndTurn(t, c.bia, c.get(t, c.bia))
}

// largeBrisaSaves has Pensantus catch Brisa in Burning Hands, her d20 a 2 (a halfling rolls a 1 again).
func (c *cave) largeBrisaSaves(t *testing.T, e *playv1.Encounter, dice []int) {
	t.Helper()
	c.passTo(t, e, "Pensantus")
	c.h.roller.queue(dice...)
	c.mustCastArea(t, c.ana, "Pensantus", burningHands, slotOfLevel(1), nil, toward(1, 0))
	sv := c.castTargetsOf(t, c.get(t, c.master))["Brisa"].GetSave()
	if sv.GetOutcome() != playv1.SaveOutcome_SAVE_OUTCOME_FAILED || sv.GetRoll().GetTotal() != 6 || sv.GetDc() != 15 {
		t.Errorf("Brisa's save = %v, want failed with a total of 6 against DC 15", sv)
	}
}

func TestSpaceRunningFightEveryActionStillGoes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name               string
		at, goblin, caster [2]int32
		open               bool
		inside             bool
		burningDice        []int
	}{
		// Brisa on (22..23, 5..6): column 23 is wall.
		{name: "over a wall", at: [2]int32{22, 5}, goblin: [2]int32{21, 4}, caster: [2]int32{21, 6}, burningDice: []int{2}},
		// Brisa on (17..18, 5..6): Goblin 2 is on (18, 6).
		{name: "over a creature", at: [2]int32{17, 5}, goblin: [2]int32{16, 5}, caster: [2]int32{16, 6}, inside: true, burningDice: []int{2, 2}},
		// Brisa on (23..24, 7..8), open floor: column 24 is past the edge.
		{name: "past the edge", at: [2]int32{23, 7}, goblin: [2]int32{22, 7}, caster: [2]int32{22, 8}, open: true, burningDice: []int{2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newAreaCave(t)
			e := c.spaceFight(t)
			if tc.open {
				c.h.svc.terrain = openFloor()
			}
			c.aim(t, map[string][2]int32{"Goblin 1": tc.goblin, "Pensantus": tc.caster})
			if tc.inside {
				c.execSQL(t, `UPDATE combatants SET grid_col = 18, grid_row = 6 WHERE id = $1`, c.id(t, "Goblin 2"))
			}
			c.putLarge(t, "Brisa", tc.at[0], tc.at[1])

			c.largeBrisaAttacksAndCasts(t, e)
			c.largeBrisaSaves(t, e, tc.burningDice)
			wantSquare(t, c, "Brisa", tc.at)
		})
	}
}

func TestSpaceRunningFightOverlappingSpacesReachBothWays(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, size string
	}{
		// The ogre on (17..18, 5..6); Toren on (18, 6).
		{"one square inside the ogre", "medium"},
		// The ogre on (17..18, 5..6); Toren on (18..19, 6..7): they share (18, 6).
		{"two big spaces", "large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			e := c.spaceFight(t)
			c.mustMove(t, c.master, "Ogro", 17, 5)
			c.execSQL(t, `UPDATE combatants SET size = $2, grid_col = 18, grid_row = 6 WHERE id = $1`, c.id(t, "Toren"), tc.size)
			for _, side := range []struct {
				attacker, key, target string
				u                     *user
			}{{"Toren", battleaxe, "Ogro", c.caio}, {"Ogro", sword, "Toren", c.master}} {
				c.passTo(t, e, side.attacker)
				tg := targetOf(c.mustOptions(t, side.u, c.get(t, side.u), side.attacker), side.key, side.target)
				if tg == nil || tg.GetDistanceFt() != 0 || tg.GetTooFar() {
					t.Fatalf("%s in %s's targets = %v, want 0 ft and in reach", side.target, side.attacker, tg)
				}
				hit := c.mustAttack(t, side.u, c.get(t, side.u), side.attacker, side.key, side.target, d20(2))
				if got := hit.GetRoll().GetOutcome(); got != playv1.AttackOutcome_ATTACK_OUTCOME_MISS {
					t.Errorf("%s's attack with a 2 = %v, want a miss", side.attacker, got)
				}
			}
		})
	}
}

// The ogre on (7..8, 9..10): column 7 is wall, column 8 floor. Toren on (6, 10) has the wall between him and the floor
// of its space; Pensantus on (9, 9) does not.
func TestRN10_SpaceRunningFightAWallSquareIsNotSeenAndTheOthersSeeIt(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.spaceFight(t)
	f.groupVision(t, false)
	f.aim(t, map[string][2]int32{"Toren": {6, 10}, "Pensantus": {9, 9}})
	f.putLarge(t, "Ogro", 7, 9)
	for _, sq := range [][2]int{{7, 9}, {7, 10}, {8, 9}, {8, 10}} {
		if f.seesSquare(t, f.caio, sq[0], sq[1]) {
			t.Fatalf("the fixture: Toren's player sees %v", sq)
		}
	}
	if !f.seesSquare(t, f.ana, 8, 9) {
		t.Fatal("the fixture: Pensantus's player does not see (8, 9)")
	}
	if got := npcLabels(f.get(t, f.caio)); slices.Contains(got, "Ogro") {
		t.Errorf("Toren's player receives %v, want no ogre: he has only its wall squares in front of him", got)
	}
	if got := npcLabels(f.get(t, f.ana)); !slices.Contains(got, "Ogro") {
		t.Errorf("Pensantus's player receives %v, want the ogre", got)
	}
}

// The ogre on (22..23, 5..6): column 23 is wall. A darkness on its two floor squares, (22, 5) and (22, 6).
func TestSpaceRunningFightAWallSquareIsNeverLit(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.spaceFight(t)
	c.putLarge(t, "Ogro", 22, 5)
	c.execSQL(t, `UPDATE encounters SET sunlight_on = true WHERE id = $1`, e.GetId())
	lit := func() bool {
		t.Helper()
		q := playdb.New(c.h.pool)
		enc, err := q.GetEncounterByID(t.Context(), e.GetId())
		if err != nil {
			t.Fatalf("read the combat: %v", err)
		}
		cs, err := q.ListCombatants(t.Context(), e.GetId())
		if err != nil {
			t.Fatalf("list the combatants: %v", err)
		}
		sun, err := c.h.svc.sunlightOf(t.Context(), q, enc, cs)
		if err != nil {
			t.Fatalf("sunlightOf() error = %v", err)
		}
		ogre, _ := combatantByID(cs, c.id(t, "Ogro"))
		return sun.lit(ogre)
	}
	if !lit() {
		t.Fatal("the fixture: the ogre is not in the sun")
	}
	c.zoneAt(t, darknessKey, "Toren", grid.Square{Col: 22, Row: 5}, grid.Square{Col: 22, Row: 6})
	if lit() {
		t.Error("the ogre is lit: its floor squares are dark, and a wall square is never lit")
	}
}

func TestSpaceRunningFightAWalkOutIsNotBlockedByWhatItStandsOn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		at, to   [2]int32
		creature bool
	}{
		// Toren on (22..23, 5..6): column 23 is wall.
		{name: "out of a wall", at: [2]int32{22, 5}, to: [2]int32{20, 5}},
		// Toren on (23..24, 7..8): (23, 7) and (23, 8) are wall, column 24 is past the edge.
		{name: "out of the wall and the edge", at: [2]int32{23, 7}, to: [2]int32{21, 7}},
		// Toren on (17..18, 5..6): an enemy of one square, Medium, is on (18, 6).
		{name: "off a creature", at: [2]int32{17, 5}, to: [2]int32{19, 5}, creature: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCave(t)
			c.spaceFight(t)
			if tc.creature {
				c.execSQL(t, `UPDATE combatants SET size = 'medium', grid_col = 18, grid_row = 6 WHERE id = $1`, c.id(t, "Goblin 2"))
			}
			c.putLarge(t, "Toren", tc.at[0], tc.at[1])
			if _, err := c.move(t, c.caio, "Toren", tc.to[0], tc.to[1]); err != nil {
				t.Fatalf("the walk out error = %v", err)
			}
			toren := c.who(t, c.caio, "Toren")
			if toren.GetCol() != tc.to[0] || toren.GetRow() != tc.to[1] || toren.GetMovementUsedDft() != 100 || toren.GetMovementLeftDft() != 200 {
				t.Errorf("Toren on (%d, %d), used %d, left %d; want %v, 100 and 200", toren.GetCol(), toren.GetRow(), toren.GetMovementUsedDft(), toren.GetMovementLeftDft(), tc.to)
			}
		})
	}
}

// Toren on (17..18, 5..6) with an enemy of one square, Medium, on (18, 6): (18..19, 5..6) still holds it.
func TestSpaceRunningFightAWalkMustEndWhollyFree(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.execSQL(t, `UPDATE combatants SET size = 'medium', grid_col = 18, grid_row = 6 WHERE id = $1`, c.id(t, "Goblin 2"))
	c.putLarge(t, "Toren", 17, 5)
	_, err := c.move(t, c.caio, "Toren", 18, 5)
	wantBlockedBy(t, "a walk that ends over the creature", err, reasonOccupied)
	if toren := c.who(t, c.caio, "Toren"); toren.GetCol() != 17 || toren.GetRow() != 5 || toren.GetMovementUsedDft() != 0 {
		t.Errorf("Toren on (%d, %d) with %d used, want (17, 5) and nothing", toren.GetCol(), toren.GetRow(), toren.GetMovementUsedDft())
	}
}

// Toren on (17..18, 5..6) with walls all around: columns 16 and 19 and rows 4 and 7.
func TestSpaceRunningFightWithNoFreeEndTheMasterMovesIt(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	var ring []grid.Square
	for i := range 4 {
		ring = append(ring, grid.Square{Col: 16, Row: 4 + i}, grid.Square{Col: 19, Row: 4 + i}, grid.Square{Col: 16 + i, Row: 4}, grid.Square{Col: 16 + i, Row: 7})
	}
	c.terrain.addWalls(ring...)
	c.putLarge(t, "Toren", 17, 5)
	opts, err := c.options(t, c.caio, "Toren")
	if err != nil {
		t.Fatalf("GetMoveOptions() error = %v", err)
	}
	if i := slices.IndexFunc(opts.GetReachable(), func(r *playv1.ReachableSquare) bool { return r.GetCol() != 17 || r.GetRow() != 5 }); i >= 0 {
		t.Errorf("the options list %v as reachable, want no free end", opts.GetReachable()[i])
	}
	_, err = c.move(t, c.caio, "Toren", 18, 5)
	wantBlockedBy(t, "a walk with no free end", err, reasonMoveBlocked)
	c.mustMove(t, c.master, "Toren", 20, 7)
	if toren := c.who(t, c.caio, "Toren"); toren.GetCol() != 20 || toren.GetRow() != 7 || toren.GetMovementUsedDft() != 0 {
		t.Errorf("after the master's move Toren on (%d, %d) with %d used, want (20, 7) and nothing", toren.GetCol(), toren.GetRow(), toren.GetMovementUsedDft())
	}
}

// The ogre on (17..18, 5..6); Toren, of one square, on (17, 6): (18, 6) costs as an occupied square, (19, 6) does not.
func TestSpaceRunningFightACreatureInsideABigOnePaysToWalkOut(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.mustMove(t, c.master, "Ogro", 17, 5)
	c.execSQL(t, `UPDATE combatants SET grid_col = 17, grid_row = 6 WHERE id = $1`, c.id(t, "Toren"))
	if _, err := c.move(t, c.caio, "Toren", 19, 6); err != nil {
		t.Fatalf("the walk out error = %v", err)
	}
	toren := c.who(t, c.caio, "Toren")
	if toren.GetCol() != 19 || toren.GetRow() != 6 || toren.GetMovementUsedDft() != 150 || toren.GetMovementLeftDft() != 150 {
		t.Errorf("Toren on (%d, %d), used %d, left %d; want (19, 6), 150 and 150", toren.GetCol(), toren.GetRow(), toren.GetMovementUsedDft(), toren.GetMovementLeftDft())
	}
}

// The ogre on (23..24, 2..3) and Toren on (23..24, 7..8): column 23 is wall, column 24 is past the edge. Goblin 1 is
// on (22, 7), beside Toren.
func TestSpaceRunningFightNoReadFailsPastTheEdge(t *testing.T) {
	t.Parallel()
	f := newFogCave(t)
	f.h.vision.SetService(f.msvc)
	f.spaceFight(t)
	f.mustMove(t, f.master, "Goblin 1", 22, 7)
	f.putLarge(t, "Ogro", 23, 2)
	f.putLarge(t, "Toren", 23, 7)

	f.wantPastTheEdgeRead(t)
	f.wantMapReadsPastTheEdge(t)
}

// wantPastTheEdgeRead checks what the combat answers with the two creatures past the edge.
func (f *fogCave) wantPastTheEdgeRead(t *testing.T) {
	t.Helper()
	for label, want := range map[string][2]int32{"Ogro": {23, 2}, "Toren": {23, 7}} {
		c := f.who(t, f.master, label)
		if c.GetCol() != want[0] || c.GetRow() != want[1] || c.GetSpaceSquares() != 2 {
			t.Errorf("the master reads %s on (%d, %d) with %d squares, want %v and 2", label, c.GetCol(), c.GetRow(), c.GetSpaceSquares(), want)
		}
	}
	for name, u := range map[string]*user{"caio": f.caio, "ana": f.ana, "bia": f.bia} {
		if toren := f.who(t, u, "Toren"); toren.GetCol() != 23 || toren.GetRow() != 7 {
			t.Errorf("%s reads Toren on (%d, %d), want (23, 7)", name, toren.GetCol(), toren.GetRow())
		}
	}
	opts, err := f.options(t, f.caio, "Toren")
	if err != nil || opts.GetMovementLeftDft() != 300 {
		t.Errorf("GetMoveOptions() = %d left, %v; want 300", opts.GetMovementLeftDft(), err)
	}
	for name, u := range map[string]*user{"master": f.master, "caio": f.caio} {
		turn := f.mustOptions(t, u, f.get(t, u), "Toren")
		if tg := targetOf(turn, battleaxe, "Goblin 1"); name == "master" && (tg == nil || tg.GetDistanceFt() != 5) {
			t.Errorf("Goblin 1 in Toren's targets = %v, want 5 ft", tg)
		}
	}
}

// wantMapReadsPastTheEdge checks the table screen and the map.
func (f *fogCave) wantMapReadsPastTheEdge(t *testing.T) {
	t.Helper()
	screen, err := f.getScreen(t, f.master)
	if err != nil || screen.GetStage().GetKind() != kCombat {
		t.Errorf("GetTableScreen() = %v, %v; want the combat", screen.GetStage().GetKind(), err)
	}
	for name, u := range map[string]*user{"master": f.master, "caio": f.caio} {
		res, err := f.mapsAs(u).GetMap(t.Context(), connect.NewRequest(&mapsv1.GetMapRequest{CampaignId: f.campaignID, MapId: f.mapID}))
		if err != nil || res.Msg.GetMap().GetId() != f.mapID {
			t.Errorf("%s: GetMap() = %v, %v; want the cave's map", name, res, err)
		}
		vis, err := f.mapsAs(u).GetMapVision(t.Context(), connect.NewRequest(&mapsv1.GetMapVisionRequest{CampaignId: f.campaignID, MapId: f.mapID}))
		if err != nil || vis.Msg.GetGridColumns() != 24 {
			t.Errorf("%s: GetMapVision() = %d columns, %v; want 24", name, vis.Msg.GetGridColumns(), err)
		}
	}
}
