package grid_test

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A terrain whose grid has negative sides has no edge: every square of it is floor but the ones its layers wall off. The
// zero grid is the opposite, with no square at all.
func TestAGridWithNegativeSidesHasNoEdge(t *testing.T) {
	t.Parallel()
	drawn := open(6,
		"...#..",
		"......",
	)
	endless := drawn
	endless.Grid = grid.Grid{Columns: -1, Rows: -1}
	none := drawn
	none.Grid = grid.Grid{}
	past, left := grid.Square{Col: 9, Row: 0}, grid.Square{Col: -3, Row: -2}
	for _, sq := range []grid.Square{past, left} {
		if !endless.Grid.Contains(sq) || endless.BlocksEffect(sq) {
			t.Errorf("%v on a terrain with no edge is a wall", sq)
		}
		if drawn.Grid.Contains(sq) || !drawn.BlocksEffect(sq) {
			t.Errorf("%v past the edge of a map is not a wall", sq)
		}
	}
	for _, sq := range []grid.Square{{Col: 0, Row: 0}, past, left} {
		if none.Grid.Contains(sq) || !none.BlocksEffect(sq) {
			t.Errorf("%v on the zero grid is not a wall", sq)
		}
	}
}

// The walls painted on a terrain with no edge stop what they stop on any other, and an area past the painted squares has
// its shape.
func TestWallsStillStopOnATerrainWithNoEdge(t *testing.T) {
	t.Parallel()
	endless := open(6,
		"...#..",
		"......",
	)
	endless.Grid = grid.Grid{Columns: -1, Rows: -1}
	past, left := grid.Square{Col: 9, Row: 0}, grid.Square{Col: -3, Row: -2}
	wall := grid.Square{Col: 3, Row: 0}
	if !endless.BlocksEffect(wall) {
		t.Error("a painted wall stops nothing on a terrain with no edge")
	}
	if got := endless.NearSide(grid.Square{Col: 0, Row: 0}, past); got != (grid.Square{Col: 2, Row: 0}) {
		t.Errorf("NearSide() = %v, want the square before the wall", got)
	}
	for _, corners := range []bool{false, true} {
		got := endless.OpenArea(left, []grid.Square{left, {Col: -4, Row: -2}}, corners)
		if want := []grid.Square{{Col: -4, Row: -2}, left}; !slices.Equal(got, want) {
			t.Errorf("OpenArea(corners %v) past the edge = %v, want %v", corners, got, want)
		}
	}
}
