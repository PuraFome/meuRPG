package space

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// What the mover's space overlaps at the start does not block its way out; anyone else keeps their side.
func TestSpaceMoveForgivesWhatTheMoverStandsOn(t *testing.T) {
	t.Parallel()
	under, far := body(1, 1, 2, grid.SizeLarge), body(5, 0, 1, grid.SizeMedium)
	under.Hostile, far.Hostile = true, true
	bodies := []Body{under, far}
	got := ForMove(grid.Space{At: grid.Square{Col: 2, Row: 2}}, bodies)
	if got[grid.Square{Col: 1, Row: 1}].Hostile || !got[grid.Square{Col: 5, Row: 0}].Hostile || len(got) != 5 {
		t.Errorf("ForMove = %v", got)
	}
	if !bodies[0].Hostile {
		t.Error("ForMove changed the bodies it was given")
	}
}

// A walk of the master's that is cut short ends on the last square where the whole space is free, opening only the doors
// the way there takes.
func TestSpaceRoomACutShortWalkEndsWhereTheSpaceIsFree(t *testing.T) {
	t.Parallel()
	from := grid.Space{At: grid.Square{Col: 0, Row: 0}, Side: 2}
	entered := []grid.Square{{Col: 1, Row: 0}, {Col: 2, Row: 0}, {Col: 3, Row: 0}}
	st := grid.Stopped{Entered: entered, Opens: []grid.Square{{Col: 2, Row: 1}, {Col: 4, Row: 1}}}
	m := grid.Mover{Size: grid.SizeLarge}
	to, opens := CutShort(terrainWith(grid.Square{Col: 4, Row: 0}), from, st, nil, m)
	if to != (grid.Square{Col: 2, Row: 0}) || !slices.Equal(opens, []grid.Square{{Col: 2, Row: 1}}) {
		t.Errorf("CutShort = %v, %v; want (2, 0) and the door on (2, 1)", to, opens)
	}
	to, opens = CutShort(terrainWith(grid.Square{Col: 2, Row: 0}, grid.Square{Col: 3, Row: 0}), from, st, nil, m)
	if to != from.At || len(opens) != 0 {
		t.Errorf("CutShort with no room = %v, %v; want the start and no door", to, opens)
	}
}
