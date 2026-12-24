package moving

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestPlanPushOfASpaceGoesAlongTheGapAndStopsWhereTheWholeSpaceCannotGo(t *testing.T) {
	t.Parallel()
	large := grid.Mover{Size: grid.SizeLarge, Side: 2}
	at := func(col, row int) grid.Square { return grid.Square{Col: col, Row: row} }
	for _, tc := range []struct {
		name   string
		walls  []grid.Square
		source grid.Space
		mover  grid.Mover
		from   grid.Square
		want   PushPlan
	}{
		{"one square from one square", nil, grid.Space{At: at(1, 1)}, grid.Mover{}, at(2, 2), PushPlan{To: at(3, 3)}},
		{"level with the far row of a big source", nil, grid.Space{At: at(1, 1), Side: 2}, grid.Mover{}, at(3, 2), PushPlan{To: at(5, 2)}},
		{"a big creature, its far side meets a wall", []grid.Square{at(7, 3)}, grid.Space{At: at(1, 2)}, large, at(4, 2), PushPlan{To: at(5, 2), Short: true}},
		{"a big creature stops where its second row does not fit", []grid.Square{at(6, 5)}, grid.Space{At: at(1, 4)}, large, at(3, 4), PushPlan{To: at(4, 4), Short: true}},
		{"one square goes past the wall beside it", []grid.Square{at(6, 5)}, grid.Space{At: at(1, 4)}, grid.Mover{}, at(3, 4), PushPlan{To: at(5, 4)}},
		{"a source inside the pushed space", nil, grid.Space{At: at(5, 3)}, large, at(4, 2), PushPlan{To: at(4, 2)}},
	} {
		if got := PlanPush(terrainWith(tc.walls...), grid.OccupantMap{}, tc.mover, tc.source, tc.from, 10, false); got != tc.want {
			t.Errorf("%s: PlanPush = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestPlanPushOfAPullStopsBesideABigSpaceOrSource(t *testing.T) {
	t.Parallel()
	at := func(col, row int) grid.Square { return grid.Square{Col: col, Row: row} }
	for _, tc := range []struct {
		name   string
		source grid.Space
		mover  grid.Mover
		from   grid.Square
		want   PushPlan
	}{
		// The source is past the far side of the Large one, whose stored square is its top left: one square would stop at (5, 4).
		{"a big creature pulled", grid.Space{At: at(6, 4)}, grid.Mover{Size: grid.SizeLarge, Side: 2}, at(1, 4), PushPlan{To: at(4, 4), Short: true}},
		{"a creature pulled by a big source", grid.Space{At: at(1, 4), Side: 2}, grid.Mover{}, at(6, 4), PushPlan{To: at(3, 4), Short: true}},
	} {
		got := PlanPush(terrainWith(), grid.OccupantMap{}, tc.mover, tc.source, tc.from, 30, true)
		if got != tc.want || tc.source.Overlaps(grid.Space{At: got.To, Side: tc.mover.Side}) {
			t.Errorf("%s: PlanPush = %+v, want %+v beside the source", tc.name, got, tc.want)
		}
	}
}
