package zonemove_test

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// sq is a square of the one row the tests roll along.
func sq(col int) grid.Square { return grid.Square{Col: col, Row: 1} }

// one is the space of a creature of one square.
func one(col int) grid.Space { return grid.Space{At: sq(col)} }

func floor(walls ...grid.Square) grid.Terrain {
	g := grid.Grid{Columns: 20, Rows: 3}
	return grid.Terrain{Grid: g, Walls: grid.LayerOf(g, walls)}
}

var sphere = zonemove.Area{Def: zonedef.Def{NearFt: 5}, SizeFt: 5}

func TestRoll(t *testing.T) {
	t.Parallel()
	seen := func(id string, col int) zonemove.Stander {
		return zonemove.Stander{ID: id, At: one(col), Seen: true, Shown: true}
	}
	hidden := func(id string, col int) zonemove.Stander { return zonemove.Stander{ID: id, At: one(col)} }
	for name, tt := range map[string]struct {
		walls    []grid.Square
		standers []zonemove.Stander
		free     bool
		stop     int
		byWall   bool
		rammed   []string
	}{
		"open floor":                     {stop: 4},
		"a creature on the way":          {standers: []zonemove.Stander{seen("a", 7)}, stop: 4},
		"a creature picked":              {standers: []zonemove.Stander{seen("a", 4)}, stop: 5, rammed: []string{"a"}},
		"held squares are skipped":       {standers: []zonemove.Stander{seen("a", 4), seen("b", 5), seen("c", 6)}, stop: 7, rammed: []string{"a"}},
		"from beside it":                 {standers: []zonemove.Stander{seen("a", 4), seen("b", 5), seen("c", 6), seen("d", 7), seen("e", 8), seen("f", 9)}, stop: 10, rammed: []string{"a"}},
		"a hidden creature before":       {standers: []zonemove.Stander{seen("a", 4), hidden("b", 5)}, stop: 5, rammed: []string{"a"}},
		"a rider and its mount picked":   {standers: []zonemove.Stander{seen("mount", 4), seen("rider", 4)}, stop: 5, rammed: []string{"mount", "rider"}},
		"the shown one is named first":   {standers: []zonemove.Stander{hidden("rider", 4), seen("mount", 4)}, stop: 5, rammed: []string{"mount", "rider"}},
		"a hidden creature picked":       {standers: []zonemove.Stander{hidden("a", 4)}, stop: 4, rammed: []string{"a"}},
		"a wall before the picked":       {walls: []grid.Square{sq(6)}, standers: []zonemove.Stander{seen("a", 4)}, stop: 7, byWall: true},
		"a wall beside the area":         {walls: []grid.Square{sq(9)}, stop: 10, byWall: true},
		"a free move goes through walls": {walls: []grid.Square{sq(6)}, free: true, stop: 4},
		"a free move stops in no wall":   {walls: []grid.Square{sq(5)}, standers: []zonemove.Stander{seen("a", 4)}, free: true, stop: 6, rammed: []string{"a"}},
	} {
		got := sphere.Roll(floor(tt.walls...), sq(10), sq(4), tt.standers, tt.free)
		if got.Stop != sq(tt.stop) || got.ByWall != tt.byWall || !slices.Equal(got.Rammed, tt.rammed) {
			t.Errorf("%s: Roll() = %+v, want stop %d, wall %v, rammed %v", name, got, tt.stop, tt.byWall, tt.rammed)
		}
	}
}

func TestAnAreaThatIsNotASphereIsPutOnTheSquare(t *testing.T) {
	t.Parallel()
	beam := zonemove.Area{Def: zonedef.Def{Shape: grid.ShapeSphere}, SizeFt: 5}
	for name, tt := range map[string]struct {
		walls []grid.Square
		free  bool
		stop  int
	}{
		"a wall the line crosses stops nothing": {walls: []grid.Square{sq(6)}, stop: 4},
		"a wall on the square":                  {walls: []grid.Square{sq(4)}, stop: 5},
		"two walls at the end":                  {walls: []grid.Square{sq(4), sq(5)}, stop: 6},
		"walls all the way":                     {walls: []grid.Square{sq(4), sq(5), sq(6), sq(7), sq(8), sq(9)}, stop: 10},
		"a free move goes onto the square":      {walls: []grid.Square{sq(4)}, free: true, stop: 4},
	} {
		got := beam.Roll(floor(tt.walls...), sq(10), sq(4), []zonemove.Stander{{ID: "a", At: one(tt.stop), Seen: true}}, tt.free)
		if got.Stop != sq(tt.stop) || got.ByWall || len(got.Rammed) != 0 {
			t.Errorf("%s: Roll() = %+v, want column %d and nobody", name, got, tt.stop)
		}
	}
}

func TestFreeAsksTheShownMapAlone(t *testing.T) {
	t.Parallel()
	for name, area := range map[string]zonemove.Area{"sphere": sphere, "beam": {SizeFt: 5}} {
		m := floor(sq(4))
		if area.Free(m, sq(4)) || !area.Free(m, sq(5)) || area.Free(m, sq(20)) {
			t.Errorf("%s: Free() does not refuse the wall and the square off the map alone", name)
		}
	}
}

func TestPreviewNamesOnlyAShownCreature(t *testing.T) {
	t.Parallel()
	for _, shown := range []bool{false, true} {
		res := sphere.Preview(floor(), sq(10), sq(4), []zonemove.Stander{{ID: "a", At: one(4), Seen: true, Shown: shown}}, 20)
		if want := map[bool]string{true: "a"}[shown]; res.GetRammedId() != want {
			t.Errorf("shown %v: rammed_id = %q, want %q", shown, res.GetRammedId(), want)
		}
		if res.GetOrigin().GetCol() != 5 || res.GetDistanceFt() != 30 || res.GetMissingFt() != 10 {
			t.Errorf("Preview() = %v, want column 5, 30 feet, 10 missing", res)
		}
	}
}

// A creature of more than one square is run into on any square of it, and the sphere stops before its space.
func TestASphereRunsIntoTheWholeSpaceOfABigCreature(t *testing.T) {
	t.Parallel()
	ogre := []zonemove.Stander{{ID: "ogre", At: grid.Space{At: grid.Square{Col: 4, Row: 0}, Side: 2}, Seen: true, Shown: true}}
	for name, tt := range map[string]struct{ from, to, stop int }{
		"its far square picked":  {from: 10, to: 4, stop: 6},
		"its near square picked": {from: 10, to: 5, stop: 6},
		"from beside it":         {from: 6, to: 4, stop: 6},
		"from inside it":         {from: 5, to: 4, stop: 5},
	} {
		got := sphere.Roll(floor(), sq(tt.from), sq(tt.to), ogre, false)
		if got.Stop != sq(tt.stop) || !slices.Equal(got.Rammed, []string{"ogre"}) {
			t.Errorf("%s: Roll() = %+v, want column %d and the ogre once", name, got, tt.stop)
		}
		res := sphere.Preview(floor(), sq(tt.from), sq(tt.to), ogre, 60)
		if res.GetRammedId() != "ogre" || int(res.GetOrigin().GetCol()) != tt.stop {
			t.Errorf("%s: Preview() = %v, want the ogre named and column %d", name, res, tt.stop)
		}
	}
}

// A map with no edge refuses its walls alone.
func TestFreeOnAMapWithNoEdgeRefusesTheWallsAlone(t *testing.T) {
	t.Parallel()
	m := floor(sq(4))
	m.Grid = grid.Grid{Columns: -1, Rows: -1}
	if sphere.Free(m, sq(4)) || !sphere.Free(m, sq(900)) || !sphere.Free(m, sq(-3)) {
		t.Error("Free() does not refuse the wall alone")
	}
}
