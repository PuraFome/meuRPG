package space

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func terrainWith(walls ...grid.Square) grid.Terrain {
	g := grid.Grid{Columns: 10, Rows: 8}
	t := grid.Terrain{Grid: g, Walls: grid.NewLayer(g), Cover: grid.NewCoverLayer(g), Doors: grid.NewDoorLayer(g)}
	for _, sq := range walls {
		t.Walls.Set(sq.Col, sq.Row, true)
	}
	return t
}

func body(col, row, side int, size grid.Size) Body {
	return Body{Space: grid.Space{At: grid.Square{Col: col, Row: row}, Side: side}, Size: size}
}

// The master is kept out by the edge, a wall on any square and a creature it may not share with; not by a column or a
// shut door, and a creature of one square not by another of one square.
func TestSpaceRoomTheMastersRefusals(t *testing.T) {
	t.Parallel()
	terrain := terrainWith(grid.Square{Col: 1, Row: 1}, grid.Square{Col: 9, Row: 1})
	terrain.Cover.Set(4, 1, grid.CoverThreeQuarters)
	terrain.Doors.Set(5, 1, grid.DoorLocked)
	others := []Body{body(0, 0, 1, grid.SizeMedium), body(7, 4, 1, grid.SizeMedium), body(1, 4, 2, grid.SizeLarge), body(4, 6, 1, grid.SizeTiny), body(5, 6, 2, grid.SizeLarge)}
	large, medium, tiny := grid.Mover{Size: grid.SizeLarge}, grid.Mover{Size: grid.SizeMedium}, grid.Mover{Size: grid.SizeTiny}
	for _, tc := range []struct {
		name           string
		col, row, side int
		mover          grid.Mover
		want           Refusal
	}{
		{"the last column, over a wall too", 9, 0, 2, large, OffMap},
		{"the last row", 0, 7, 2, large, OffMap},
		{"a wall on a far square, a creature on an earlier one", 0, 0, 2, large, Wall},
		{"a column and a shut door", 4, 0, 2, large, Fits},
		{"a creature on a far square", 6, 3, 2, large, Taken},
		{"one square onto one square", 7, 4, 1, medium, Fits},
		{"one square onto a big creature's far square", 2, 5, 1, medium, Taken},
		{"Tiny with Tiny", 4, 6, 1, tiny, Fits},
		{"Tiny onto a big creature", 6, 7, 1, tiny, Taken},
	} {
		s := grid.Space{At: grid.Square{Col: tc.col, Row: tc.row}, Side: tc.side}
		if got := ForMaster(terrain, s, others, tc.mover); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSpaceRoomAnOccupiedSquareKeepsTheLargestAndAnyEnemy(t *testing.T) {
	t.Parallel()
	foe := body(0, 0, 1, grid.SizeSmall)
	foe.Hostile = true
	got := Occupants([]Body{body(0, 0, 2, grid.SizeLarge), foe})
	want := grid.Occupant{Size: grid.SizeLarge, Hostile: true}
	if len(got) != 4 || got[grid.Square{}] != want {
		t.Errorf("Occupants = %v, want four squares and %v on the first", got, want)
	}
}

func TestSpaceRoomNearGoesRingByRing(t *testing.T) {
	t.Parallel()
	var asked []grid.Square
	got, ok := Near(grid.Square{Col: 5, Row: 5}, 2, func(sq grid.Square) bool {
		asked = append(asked, sq)
		return sq == grid.Square{Col: 3, Row: 5}
	})
	if !ok || got != (grid.Square{Col: 3, Row: 5}) || asked[0] != (grid.Square{Col: 4, Row: 4}) || len(asked) != 16 {
		t.Errorf("Near = %v %v after %v", got, ok, asked)
	}
	if _, ok := Near(grid.Square{}, 1, func(grid.Square) bool { return false }); ok {
		t.Error("Near found a square")
	}
}
