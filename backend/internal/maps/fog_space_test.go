package maps

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// A creature of more than one square sees from every square it takes (#973). The scene is dark: only darkvision of 15 ft
// (3 squares) reaches.
func spaceScene(t *testing.T, spaces map[string]grid.Space) *sight {
	t.Helper()
	g := grid.Grid{Columns: 30, Rows: 4}
	lit, err := vision.Compile(vision.Scene{Grid: g, Base: grid.Dark})
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return &sight{
		g: g, entry: &litEntry{lit: lit, views: map[vision.Viewer]*vision.View{}},
		members: []link.PartyMember{{CharacterID: "druid", UserID: "u", Senses: vision.Senses{DarkvisionFt: 15}}},
		stands:  map[string]grid.Square{"druid": {}}, spaces: spaces,
	}
}

func TestSpaceFogABigCharacterSeesFromEverySquare(t *testing.T) {
	t.Parallel()
	far := grid.Square{Col: 4}
	for _, tc := range []struct {
		spaces map[string]grid.Space
		want   bool
	}{{nil, false}, {map[string]grid.Space{"druid": {Side: 2}}, true}} {
		view, _ := spaceScene(t, tc.spaces).viewOf("u")
		if got := view.At(far) >= vision.SeenGrey; got != tc.want {
			t.Errorf("spaces %v: sees %v = %v, want %v", tc.spaces, far, got, tc.want)
		}
	}
}

func TestSpaceFogAFamiliarsEyesAreOnEverySquareAndInRangeByTheGap(t *testing.T) {
	t.Parallel()
	mine := map[string]grid.Square{"druid": {}}
	member := link.PartyMember{CharacterID: "druid", Eyes: &link.FamiliarEyes{CreatureID: "owl"}}
	for _, tc := range []struct {
		name   string
		col    int
		spaces map[string]grid.Space
		eyes   int
	}{
		{"a big familiar", 10, map[string]grid.Space{"owl": {At: grid.Square{Col: 10}, Side: 2}}, 4},
		{"21 squares from a one-square character", 21, nil, 0},
		{"21 squares from a big character, a gap of 20", 21, map[string]grid.Space{"druid": {Side: 2}}, 1},
	} {
		combat := link.CombatPositions{Creatures: map[string]grid.Square{"owl": {Col: tc.col}}, Spaces: tc.spaces}
		got, err := familiarViewers(t.Context(), nil, mine, combat, member)
		if err != nil || len(got) != tc.eyes {
			t.Errorf("%s: %d eyes (error %v), want %d", tc.name, len(got), err, tc.eyes)
		}
	}
}
