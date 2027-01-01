package moving

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// open is a map of 12 x 9 squares with nothing on it: its middle is (6, 4).
var open = grid.Terrain{Grid: grid.Grid{Columns: 12, Rows: 9}}

func one(col, row int) []grid.Space {
	return []grid.Space{{At: grid.Square{Col: col, Row: row}, Side: 1}}
}

// A creature of the party's side stands as near a player's character as it can, and among those squares on the one
// farthest from the middle of the fight, then the first by row. An enemy still keeps its distance.
func TestAFriendIsPlacedBesideThePlayersCharacters(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		party []grid.Space
		want  grid.Square
	}{
		"farther from the middle": {party: one(1, 1), want: grid.Square{Col: 0, Row: 0}},
		"then first by row":       {party: one(6, 4), want: grid.Square{Col: 5, Row: 3}},
		"the nearest of any":      {party: append(one(6, 4), one(10, 7)...), want: grid.Square{Col: 11, Row: 8}},
	} {
		p := NewPlacement(open, tc.party, tc.party, nil, nil)
		if got, ok := p.Next(1, true); !ok || got != tc.want {
			t.Errorf("%s: Next(friend) = %v %v, want %v", name, got, ok, tc.want)
		}
	}
	party := one(1, 1)
	if got, ok := NewPlacement(open, party, party, nil, nil).Next(1, false); !ok || got != (grid.Square{Col: 6, Row: 4}) {
		t.Errorf("Next(enemy) = %v %v, want the middle", got, ok)
	}
}

// With no player's character on the map, a friend keeps from the enemies the distance an enemy keeps from the
// characters, whether the enemy stood there already or was placed just before.
func TestAFriendWithNoCharacterOnTheMapKeepsFromTheEnemies(t *testing.T) {
	t.Parallel()
	placedNow := NewPlacement(open, nil, nil, nil, nil)
	if got, ok := placedNow.Next(1, false); !ok || got != (grid.Square{Col: 6, Row: 4}) {
		t.Fatalf("Next(enemy) = %v %v, want the middle", got, ok)
	}
	for name, p := range map[string]*Placement{"placed just before": placedNow, "already there": NewPlacement(open, one(6, 4), nil, one(6, 4), nil)} {
		got, ok := p.Next(1, true)
		if !ok || got != (grid.Square{Col: 6, Row: 1}) {
			t.Errorf("%s: Next(friend) = %v %v, want (6, 1), out of the enemy's reach", name, got, ok)
		}
	}
}
