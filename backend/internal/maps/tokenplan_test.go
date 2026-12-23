package maps

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The plan of a move outside combat: where each token ends, how far it got and why it stopped.

func planTerrain() grid.Terrain {
	g := grid.Grid{Columns: 16, Rows: 6}
	t := grid.Terrain{Grid: g, Walls: grid.NewLayer(g), NoPass: grid.NewLayer(g), Doors: grid.NewDoorLayer(g)}
	t.NoPass.Set(8, 2, true)
	t.Walls.Set(12, 4, true)
	return t
}

func sqr(c, r int) grid.Square { return grid.Square{Col: c, Row: r} }

func TestALoneTokenGoesAllTheWayWhenNothingIsInTheWay(t *testing.T) {
	t.Parallel()
	p := planMove(planTerrain(), []grid.Square{sqr(1, 1)}, sqr(5, 1), nil)
	if !p.moved || p.blocked != -1 || len(p.steps) != 1 {
		t.Fatalf("plan = %+v, want one token that moved", p)
	}
	if s := p.steps[0]; s.reached != sqr(5, 1) || s.asked != 4 || s.moved != 4 || s.stop != grid.StopNone {
		t.Errorf("step = %+v, want 4 of 4 squares, no stop", s)
	}
}

func TestALoneTokenStopsBeforeACantPassSquareAndSaysSo(t *testing.T) {
	t.Parallel()
	p := planMove(planTerrain(), []grid.Square{sqr(3, 2)}, sqr(13, 2), nil)
	s := p.steps[0]
	if s.reached != sqr(7, 2) || s.asked != 10 || s.moved != 4 || s.stop != grid.StopNoPass {
		t.Errorf("step = %+v, want it stopped at (7,2) after 4 of 10 squares by the can't-pass square", s)
	}
	if !p.moved {
		t.Error("a move that got four squares is not moved")
	}
}

func TestALoneTokenThatCannotTakeAStepDoesNotMove(t *testing.T) {
	t.Parallel()
	p := planMove(planTerrain(), []grid.Square{sqr(7, 2)}, sqr(10, 2), nil)
	if p.moved || p.steps[0].moved != 0 || p.steps[0].stop != grid.StopNoPass || p.steps[0].reached != sqr(7, 2) {
		t.Errorf("plan = %+v, want nobody moved, stopped by the can't-pass square", p)
	}
}

func TestAGroupKeepsItsOffsetAndMovesTogether(t *testing.T) {
	t.Parallel()
	starts := []grid.Square{sqr(1, 1), sqr(2, 1), sqr(1, 2)}
	p := planMove(planTerrain(), starts, sqr(4, 1), nil)
	if !p.moved || p.blocked != -1 {
		t.Fatalf("plan = %+v, want the group moved", p)
	}
	want := []grid.Square{sqr(4, 1), sqr(5, 1), sqr(4, 2)}
	for i, w := range want {
		if p.steps[i].reached != w || p.steps[i].moved != grid.RangeSquares(starts[i], w) {
			t.Errorf("token %d = %+v, want it at %v", i, p.steps[i], w)
		}
	}
}

func TestAGroupWhoseArrivalSquareDoesNotFitDoesNotMoveAndNamesWho(t *testing.T) {
	t.Parallel()
	// The anchor's arrival (7,2) is free, the second one's (8,2) is a can't-pass square.
	starts := []grid.Square{sqr(3, 2), sqr(4, 2), sqr(3, 3)}
	p := planMove(planTerrain(), starts, sqr(7, 2), nil)
	if p.moved || p.blocked != 1 {
		t.Fatalf("plan = %+v, want nobody moved and the second one named", p)
	}
	for i, s := range p.steps {
		if s.reached != starts[i] || s.moved != 0 {
			t.Errorf("token %d moved in a group that was refused: %+v", i, s)
		}
	}
	if p.steps[1].stop != grid.StopNoPass {
		t.Errorf("the named token's stop = %q, want no_pass", p.steps[1].stop)
	}
}

func TestAGroupGoingOffTheMapIsRefused(t *testing.T) {
	t.Parallel()
	p := planMove(planTerrain(), []grid.Square{sqr(14, 1), sqr(15, 1)}, sqr(15, 1), nil)
	if p.moved || p.blocked != 1 || p.steps[1].stop != grid.StopWall {
		t.Errorf("plan = %+v, want the second one refused by the edge of the map", p)
	}
}

func TestAMoveThatOpensClosedDoorsListsThem(t *testing.T) {
	t.Parallel()
	tr := planTerrain()
	tr.Doors.Set(4, 1, grid.DoorClosed)
	p := planMove(tr, []grid.Square{sqr(1, 1)}, sqr(6, 1), nil)
	if got := p.steps[0].opens; len(got) != 1 || got[0] != sqr(4, 1) {
		t.Errorf("opens = %v, want the door at (4,1)", got)
	}
}

// A move walks into the traps that stop it: the first square of the area ends a token's way, and in a group each trap takes the token that
// gets to it in the fewest squares, then the one asked first.
func TestAMoveStopsAtATrapsArea(t *testing.T) {
	t.Parallel()
	area := func(squares ...grid.Square) grid.Squares { return squares }
	all := func(n int) []bool { return slices.Repeat([]bool{true}, n) }
	type want struct {
		at      grid.Square
		stopped bool // the trap cut its way short
		trapped bool // the trap is this token's to fire
	}
	cases := map[string]struct {
		starts []grid.Square
		to     grid.Square
		traps  []moveTrap
		want   []want
	}{
		"a lone token stops on the first square of the area": {
			[]grid.Square{sqr(1, 1)},
			sqr(8, 1),
			[]moveTrap{{area(sqr(5, 1), sqr(6, 1)), all(1)}},
			[]want{{sqr(5, 1), true, true}},
		},
		"a move that ends on the first square was not cut short": {
			[]grid.Square{sqr(1, 1)},
			sqr(5, 1),
			[]moveTrap{{area(sqr(5, 1)), all(1)}},
			[]want{{sqr(5, 1), false, true}},
		},
		"a known trap is walked over": {
			[]grid.Square{sqr(1, 1)},
			sqr(8, 1),
			[]moveTrap{{area(sqr(5, 1)), []bool{false}}},
			[]want{{sqr(8, 1), false, false}},
		},
		"a token that starts in the area leaves it": {
			[]grid.Square{sqr(1, 1)},
			sqr(8, 1),
			[]moveTrap{{area(sqr(1, 1), sqr(2, 1)), all(1)}},
			[]want{{sqr(8, 1), false, false}},
		},
		"one trap takes one token of two, the first asked at the same distance": {
			[]grid.Square{sqr(1, 1), sqr(1, 3)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(4, 1), sqr(4, 3)), all(2)}},
			[]want{{sqr(4, 1), true, true}, {sqr(7, 3), false, false}},
		},
		"the token that gets there in fewer squares takes it": {
			[]grid.Square{sqr(1, 1), sqr(3, 3)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(5, 1), sqr(5, 3)), all(2)}},
			[]want{{sqr(7, 1), false, false}, {sqr(5, 3), true, true}},
		},
		"two traps take a token each": {
			[]grid.Square{sqr(1, 1), sqr(1, 3)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(4, 1)), all(2)}, {area(sqr(5, 3)), all(2)}},
			[]want{{sqr(4, 1), true, true}, {sqr(5, 3), true, true}},
		},
		"a stopped token enters no further trap": {
			[]grid.Square{sqr(1, 1), sqr(2, 1)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(4, 1)), []bool{true, false}}, {area(sqr(6, 1)), all(2)}},
			[]want{{sqr(4, 1), true, true}, {sqr(6, 1), true, true}},
		},
		"traps under one square are all taken by who stops there": {
			[]grid.Square{sqr(1, 1), sqr(1, 3)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(4, 1)), all(2)}, {area(sqr(4, 1), sqr(5, 3)), all(2)}},
			[]want{{sqr(4, 1), true, true}, {sqr(7, 3), false, false}},
		},
		"an NPC neither stops nor takes the trap": {
			[]grid.Square{sqr(1, 1), sqr(1, 3)},
			sqr(7, 1),
			[]moveTrap{{area(sqr(4, 1), sqr(4, 3)), []bool{false, true}}},
			[]want{{sqr(7, 1), false, false}, {sqr(4, 3), true, true}},
		},
		"a line through a wall stops on the next standable square of the area": {
			[]grid.Square{sqr(10, 4), sqr(10, 5)},
			sqr(15, 4),
			[]moveTrap{{area(sqr(12, 4), sqr(13, 4)), all(2)}},
			[]want{{sqr(13, 4), true, true}, {sqr(15, 5), false, false}},
		},
		"an area that is all wall stops nobody": {
			[]grid.Square{sqr(10, 4), sqr(10, 5)},
			sqr(15, 4),
			[]moveTrap{{area(sqr(12, 4)), all(2)}},
			[]want{{sqr(15, 4), false, false}, {sqr(15, 5), false, false}},
		},
		"a diagonal stop counts the squares as the range does": {
			[]grid.Square{sqr(1, 1), sqr(1, 3)},
			sqr(3, 2),
			[]moveTrap{{area(sqr(2, 2)), all(2)}},
			[]want{{sqr(2, 2), true, true}, {sqr(3, 4), false, false}},
		},
		"a longer diagonal stop counts the squares as the range does": {
			[]grid.Square{sqr(1, 1), sqr(9, 1)},
			sqr(5, 3),
			[]moveTrap{{area(sqr(4, 3)), all(2)}},
			[]want{{sqr(4, 3), true, true}, {sqr(13, 3), false, false}},
		},
		"a refused group stops and fires nothing": {
			[]grid.Square{sqr(3, 2), sqr(4, 2)},
			sqr(7, 2),
			[]moveTrap{{area(sqr(5, 2)), all(2)}},
			[]want{{sqr(3, 2), false, false}, {sqr(4, 2), false, false}},
		},
	}
	for name, c := range cases {
		p := planMove(planTerrain(), c.starts, c.to, c.traps)
		for i, w := range c.want {
			s := p.steps[i]
			if s.reached != w.at || s.trapped != w.trapped || (s.stop == grid.StopMarked) != w.stopped || (p.blocked < 0 && s.moved != grid.RangeSquares(c.starts[i], w.at)) {
				t.Errorf("%s: token %d = %+v, want %+v", name, i, s, w)
			}
		}
	}
}

// The landings of a group go in the order the tokens got to their traps along their lines, whatever the range each moved.
func TestTheStoppedTokensLandInTheOrderTheyGotThere(t *testing.T) {
	t.Parallel()
	steps := []tokenStep{{trapped: true, walked: 4, moved: 2}, {}, {trapped: true, walked: 3, moved: 3}}
	if got := landingOrder(steps, []int{0, 1, 2}); !slices.Equal(got, []int{2, 0, 1}) {
		t.Errorf("landingOrder = %v, want the one that entered fewer squares first, then the one no trap stopped", got)
	}
}
