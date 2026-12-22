package reach

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestBeyondIsPastTheRangeAndItsSlack(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		dist, limit, slack int32
		want               bool
	}{{60, 60, 0, false}, {61, 60, 0, true}, {65, 60, 5, false}, {66, 60, 5, true}} {
		if got := Beyond(c.dist, c.limit, c.slack); got != c.want {
			t.Errorf("Beyond(%d, %d, %d) = %v, want %v", c.dist, c.limit, c.slack, got, c.want)
		}
	}
}

func TestBetweenIsUnknownWithoutBothSquares(t *testing.T) {
	t.Parallel()
	pos := map[string]grid.Square{"a": {Col: 3, Row: 7}, "b": {Col: 6, Row: 7}}
	if d, ok := Between(pos, "a", "b"); !ok || d != 15 {
		t.Errorf("Between(a, b) = %d, %v, want 15, true", d, ok)
	}
	for _, c := range [][2]string{{"a", "x"}, {"x", "b"}, {"x", "y"}} {
		if d, ok := Between(pos, c[0], c[1]); ok || d != 0 {
			t.Errorf("Between(%s, %s) = %d, %v, want 0, false", c[0], c[1], d, ok)
		}
	}
}

func TestBehindCoverNeedsBothSquaresAndAWall(t *testing.T) {
	t.Parallel()
	g := grid.Grid{Columns: 10, Rows: 10}
	pos := map[string]grid.Square{"a": {Col: 3, Row: 7}, "b": {Col: 6, Row: 7}}
	open := grid.Terrain{Grid: g, Walls: grid.NewLayer(g)}
	if BehindCover(open, pos, "a")("b") {
		t.Error("b is behind cover on an open map")
	}
	walled := grid.Terrain{Grid: g, Walls: grid.NewLayer(g)}
	walled.Walls.Set(4, 7, true)
	behind := BehindCover(walled, pos, "a")
	if !behind("b") || behind("a") || behind("x") || BehindCover(walled, pos, "x")("b") {
		t.Error("b should be behind the wall, and no one else (the caster, a character with no square, a caster with none)")
	}
}

func TestMeleeIsTheLongestReachOfTheOpportunityAttacks(t *testing.T) {
	t.Parallel()
	sword := link.Attack{Melee: true}
	glaive := link.Attack{Melee: true, ReachFt: 10}
	thrown := link.Attack{Melee: true, RangeFt: 20, LongRangeFt: 60}
	bow := link.Attack{RangeFt: 80, LongRangeFt: 320}
	breath := link.Attack{Melee: true, Save: true, ReachFt: 15}
	cases := []struct {
		name    string
		attacks []link.Attack
		want    int
	}{
		{"the longest", []link.Attack{sword, glaive}, 10},
		{"a thrown weapon reaches 5 ft", []link.Attack{thrown}, 5},
		{"no melee attack", []link.Attack{bow, breath}, 0},
		{"none", nil, 0},
	}
	for _, c := range cases {
		if got := Melee(c.attacks); got != c.want {
			t.Errorf("%s: Melee = %d, want %d", c.name, got, c.want)
		}
	}
	if !Opportunity(sword) || Opportunity(bow) || Opportunity(breath) {
		t.Error("Opportunity: want a melee attack rolled to hit, and no other")
	}
}
