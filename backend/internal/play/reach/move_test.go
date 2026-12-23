package reach

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestRunAfterWalk(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		last, length int
		flier        bool
		want         int
	}{
		{"no move keeps the start", 50, 0, false, 50},
		{"walks add up", 50, 100, false, 150},
		{"a flier has none", 50, 100, true, 0},
	} {
		if got := RunAfterWalk(tc.last, tc.length, tc.flier); got != tc.want {
			t.Errorf("%s: RunAfterWalk() = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestWordsOfAMove(t *testing.T) {
	t.Parallel()
	if got := SurfaceExtraOf(grid.SurfaceWater); got != playv1.SurfaceExtra_SURFACE_EXTRA_SWIM {
		t.Errorf("SurfaceExtraOf(water) = %v", got)
	}
	if got, ok := CoverMarkKey(playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS); !ok || got != "three_quarters" {
		t.Errorf("CoverMarkKey() = %q, %v", got, ok)
	}
	if _, ok := CoverMarkKey(playv1.CoverDegree_COVER_DEGREE_UNSPECIFIED); ok {
		t.Error("CoverMarkKey(unspecified) is a mark")
	}
}

func TestRefusedSquares(t *testing.T) {
	t.Parallel()
	terrain := grid.Terrain{Grid: grid.Grid{Columns: 3, Rows: 1}}
	from := grid.Square{}
	got := RefusedSquares(terrain, from, 2*grid.DFtPerSquare, map[grid.Square]bool{{Col: 1}: true}, grid.OccupantMap{}, grid.Mover{})
	if len(got) != 1 || got[0].GetCol() != 2 {
		t.Errorf("RefusedSquares() = %v, want the far square alone", got)
	}
}
