package space

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestSpacePushGoesAlongTheGapAndStopsWhereTheWholeSpaceCannotGo(t *testing.T) {
	t.Parallel()
	large := grid.Mover{Size: grid.SizeLarge, Side: 2}
	at := func(col, row int) grid.Square { return grid.Square{Col: col, Row: row} }
	for _, tc := range []struct {
		name   string
		walls  []grid.Square
		source grid.Space
		mover  grid.Mover
		from   grid.Square
		want   Pushed
	}{
		{"one square from one square", nil, grid.Space{At: at(1, 1)}, grid.Mover{}, at(2, 2), Pushed{To: at(3, 3)}},
		{"level with the far row of a big source", nil, grid.Space{At: at(1, 1), Side: 2}, grid.Mover{}, at(3, 2), Pushed{To: at(5, 2)}},
		{"a big creature, its far side meets a wall", []grid.Square{at(7, 3)}, grid.Space{At: at(1, 2)}, large, at(4, 2), Pushed{To: at(5, 2), Short: true}},
		{"a source inside the pushed space", nil, grid.Space{At: at(5, 3)}, large, at(4, 2), Pushed{To: at(4, 2)}},
	} {
		if got := Push(terrainWith(tc.walls...), grid.OccupantMap{}, tc.mover, tc.source, tc.from, 10); got != tc.want {
			t.Errorf("%s: Push = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
