package moving

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The straight line of a push and of a pull (#869): a pull stops in the last free square before the attacker, a
// creature in the way stops either, and a 5 ft diagonal is one square.
func TestPlanPushPushesAndPulls(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 10, Rows: 10}
	terrain := grid.Terrain{Grid: g, Walls: grid.NewLayer(g), Surface: grid.NewSurfaceLayer(g)}
	sq := func(c, r int) grid.Square { return grid.Square{Col: c, Row: r} }
	mover := grid.Mover{Size: grid.SizeMedium}
	for _, tc := range []struct {
		name         string
		source, from grid.Square
		feet         int
		pull         bool
		blocked      []grid.Square
		to           grid.Square
		short        bool
	}{
		{name: "a 5 ft diagonal push is one square", source: sq(1, 1), from: sq(2, 2), feet: 5, to: sq(3, 3)},
		{name: "a 10 ft pull", source: sq(1, 1), from: sq(6, 1), feet: 10, pull: true, to: sq(4, 1)},
		{name: "a pull stops before the attacker", source: sq(1, 1), from: sq(3, 1), feet: 30, pull: true, to: sq(2, 1), short: true},
		{name: "a pull from next to the attacker", source: sq(1, 1), from: sq(2, 1), feet: 5, pull: true, to: sq(2, 1), short: true},
		{name: "a creature stops a pull", source: sq(1, 1), from: sq(6, 1), feet: 15, pull: true, blocked: []grid.Square{sq(4, 1)}, to: sq(5, 1), short: true},
	} {
		occ := grid.OccupantMap{tc.source: {Size: grid.SizeMedium, Hostile: true}}
		for _, b := range tc.blocked {
			occ[b] = grid.Occupant{Size: grid.SizeMedium, Hostile: true}
		}
		got := PlanPush(terrain, occ, mover, grid.Space{At: tc.source}, tc.from, tc.feet, tc.pull)
		if got.To != tc.to || got.Short != tc.short {
			t.Errorf("%s: %+v, want to %v short %v", tc.name, got, tc.to, tc.short)
		}
	}
}
