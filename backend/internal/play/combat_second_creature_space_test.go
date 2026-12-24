package play

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The second creature of a weapon cantrip is measured between the spaces the creatures take, as an attack's reach is:
// from the nearest squares of both, with a line of effect from any of them. These tests need no database.

// secondCombatant is a standing combatant of the size whose stored square is (col, row).
func secondCombatant(id, side, size string, col, row int32) playdb.Combatant {
	return playdb.Combatant{ID: id, Label: id, Side: side, Size: size, GridCol: &col, GridRow: &row}
}

func listedSeconds(walls []grid.Square, withinFt int, cs ...playdb.Combatant) []string {
	g := grid.Grid{Columns: 12, Rows: 12}
	terrain := grid.Terrain{Grid: g, Walls: grid.NewLayer(g), Cover: grid.NewCoverLayer(g), Doors: grid.NewDoorLayer(g)}
	for _, sq := range walls {
		terrain.Walls.Set(sq.Col, sq.Row, true)
	}
	var ids []string
	sees := func(playdb.Combatant) bool { return true }
	for _, s := range secondListOf(playdb.Encounter{}, terrain, cs, nil, sees, cs[0], cs[1].ID, withinFt) {
		ids = append(ids, s.GetCombatantId())
	}
	return ids
}

func TestTheSecondCreatureIsMeasuredBetweenTheSpaces(t *testing.T) {
	t.Parallel()
	attacker := secondCombatant("attacker", "party", "medium", 9, 9)
	for _, tc := range []struct {
		name  string
		walls []grid.Square
		ft    int
		cs    []playdb.Combatant
	}{
		{"a large creature whose stored square alone is out of the distance", nil, 5, []playdb.Combatant{
			attacker, secondCombatant("target", "foes", "medium", 5, 5), secondCombatant("near", "foes", "large", 3, 5),
		}},
		{"a creature at the far side of a large target", nil, 5, []playdb.Combatant{
			attacker, secondCombatant("target", "foes", "large", 5, 5), secondCombatant("near", "foes", "medium", 7, 6),
		}},
		{"a wall between the stored squares that another square of the large creature passes by", []grid.Square{{Col: 1, Row: 2}}, 10, []playdb.Combatant{
			attacker, secondCombatant("target", "foes", "medium", 2, 2), secondCombatant("near", "foes", "large", 0, 3),
		}},
	} {
		if got := listedSeconds(tc.walls, tc.ft, tc.cs...); !slices.Equal(got, []string{"near"}) {
			t.Errorf("%s: listed = %v, want near", tc.name, got)
		}
	}
}
