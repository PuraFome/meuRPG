package grid_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// testdata/cube_at_point.json is read by this test and by web/src/app/core/combat/spell-area.spec.ts, so the outline the
// browser draws for a cube centered on a point has the server's squares.
func TestCubeAtAPointMatchesTheSquaresTheBrowserDraws(t *testing.T) {
	raw, err := os.ReadFile("testdata/cube_at_point.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Columns, Rows int
		Cases         []struct {
			Name    string
			SideFt  int
			Origin  [2]int
			Squares [][2]int
		}
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("the fixture has no case")
	}
	for _, c := range f.Cases {
		var got [][2]int
		a := grid.Area{Shape: grid.ShapeCube, SizeFt: c.SideFt}
		for _, s := range a.FromPoint(grid.Square{Col: c.Origin[0], Row: c.Origin[1]}) {
			if s.Col >= 0 && s.Row >= 0 && s.Col < f.Columns && s.Row < f.Rows {
				got = append(got, [2]int{s.Col, s.Row})
			}
		}
		if !slices.Equal(got, c.Squares) {
			t.Errorf("%s: squares = %v, want %v", c.Name, got, c.Squares)
		}
	}
}
