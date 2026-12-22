package moving

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestTheCreatureAJumpDragsEndsBehindTheLandingOrOnTheNearestDrySquare(t *testing.T) {
	t.Parallel()
	from, to := grid.Square{Col: 1, Row: 2}, grid.Square{Col: 3, Row: 2}
	behind := grid.Square{Col: 2, Row: 2}
	open := func() grid.Terrain {
		g := grid.Grid{Columns: 6, Rows: 5}
		return grid.Terrain{Grid: g, Walls: grid.NewLayer(g), Surface: grid.NewSurfaceLayer(g)}
	}
	only := func(squares ...grid.Square) func(grid.Square) bool {
		return func(sq grid.Square) bool { return slices.Contains(squares, sq) }
	}
	all := func(grid.Square) bool { return true }
	but := func(taken grid.Square) func(grid.Square) bool {
		return func(sq grid.Square) bool { return sq != taken }
	}
	for name, tc := range map[string]struct {
		water, walls []grid.Square
		free         func(grid.Square) bool
		want         grid.Square
		none         bool
	}{
		"behind":                      {free: all, want: behind},
		"behind taken: reading order": {free: but(behind), want: grid.Square{Col: 2, Row: 1}},
		"behind in water":             {water: []grid.Square{behind}, free: all, want: grid.Square{Col: 2, Row: 1}},
		"behind a wall":               {walls: []grid.Square{behind}, free: all, want: grid.Square{Col: 2, Row: 1}},
		"dry before a nearer water": {
			water: []grid.Square{behind}, free: only(behind, grid.Square{Col: 4, Row: 3}), want: grid.Square{Col: 4, Row: 3},
		},
		"water as the last resort": {water: []grid.Square{behind}, free: only(behind), want: behind},
		"no room":                  {free: only(), none: true},
		"not the landing":          {free: only(to), none: true},
	} {
		terrain := open()
		for _, sq := range tc.water {
			terrain.Surface.Set(sq.Col, sq.Row, grid.SurfaceWater)
		}
		for _, sq := range tc.walls {
			terrain.Walls.Set(sq.Col, sq.Row, true)
		}
		got, ok := JumpDragSquare(terrain, from, to, grid.Mover{Size: grid.SizeMedium}, tc.free)
		if ok == tc.none || got != tc.want && !tc.none {
			t.Errorf("%s: JumpDragSquare = %v, %v; want %v, %v", name, got, ok, tc.want, !tc.none)
		}
	}
}

func TestAJumpOfOneSquareLeavesTheDraggedCreatureWhereItBegan(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 4, Rows: 4}
	from := grid.Square{Col: 1, Row: 1}
	got, ok := JumpDragSquare(grid.Terrain{Grid: g}, from, grid.Square{Col: 2, Row: 1}, grid.Mover{Size: grid.SizeMedium}, func(grid.Square) bool { return true })
	if !ok || got != from {
		t.Errorf("JumpDragSquare = %v, %v; want %v", got, ok, from)
	}
}
