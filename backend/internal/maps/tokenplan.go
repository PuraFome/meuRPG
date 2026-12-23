package maps

import (
	"cmp"
	"math"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// tokenStep is what a move does to one token: where it ends, how many squares it was asked
// to go and really went (both as grid.RangeSquares counts them), why it stopped early, and the closed doors it walked through.
type tokenStep struct {
	reached      grid.Square
	asked, moved int
	stop         grid.StopReason
	opens        []grid.Square
	// inTheWay is the square that stopped it: the next one past reached on the way to the destination.
	inTheWay grid.Square
	// trapped says a trap's area stopped it on the way, or holds the square it walked into first.
	trapped bool
	// walked is how many squares of a group's line a trapped token entered to get to the trap: it orders the landings.
	walked int
	// freeAt is where the token ends on a map with no grid, in base points (nil on a grid).
	freeAt *[2]int32
}

// movePlan is the plan of a move outside combat.
type movePlan struct {
	steps []tokenStep
	// moved says some token changed square.
	moved bool
	// blocked is the index of the first token of a group whose arrival square did not fit,
	// -1 when nothing was refused.
	blocked int
}

// moveTrap is a trap a move outside combat may walk into.
type moveTrap struct {
	area grid.Squares
	// stops says, per token of the move, whether the trap stops it: a player's character that does not know it.
	stops []bool
}

// planMove plans the move of the tokens standing on starts, the first being the anchor, whose
// destination is anchorTo. A lone token walks the straight line and stops before the first wall,
// locked door or can't-pass square, with no limit of movement (it is not combat), and on the first
// square of the area of a trap that stops it. Several tokens keep their offset from the anchor and
// all arrive or none does: the group moves only when every arrival square is on the map and standable
// (walls on the line between do not stop it, so a group may cross what a lone token could not; the
// arrival squares are what the master sees on the screen). The traps on the way of a group do stop
// its tokens, one each (stopAtTraps).
func planMove(t grid.Terrain, starts []grid.Square, anchorTo grid.Square, traps []moveTrap) movePlan {
	if len(starts) == 1 {
		return planAlone(t, starts[0], anchorTo, traps)
	}
	plan := movePlan{steps: make([]tokenStep, len(starts)), blocked: -1}
	dc, dr := anchorTo.Col-starts[0].Col, anchorTo.Row-starts[0].Row
	dests := make([]grid.Square, len(starts))
	for i, from := range starts {
		dests[i] = grid.Square{Col: from.Col + dc, Row: from.Row + dr}
		plan.steps[i] = tokenStep{reached: from, asked: grid.RangeSquares(from, dests[i])}
		if plan.blocked < 0 && from != dests[i] && !t.Standable(dests[i]) {
			plan.blocked = i
			plan.steps[i].stop, plan.steps[i].inTheWay = groupStop(t, dests[i]), dests[i]
		}
	}
	if plan.blocked >= 0 {
		return plan
	}
	for i, dest := range dests {
		plan.moved = plan.moved || dest != plan.steps[i].reached
		plan.steps[i].reached, plan.steps[i].moved = dest, plan.steps[i].asked
	}
	stopAtTraps(t, plan.steps, starts, dests, traps)
	return plan
}

// groupStop is why a group's arrival square does not fit.
func groupStop(t grid.Terrain, dest grid.Square) grid.StopReason {
	if t.Grid.Contains(dest) && t.NoPass.Has(dest) && !t.Walls.Has(dest) {
		return grid.StopNoPass
	}
	return grid.StopWall
}

// catches says the trap stops the token of the move that stands on from: a token that
// already stands in the area walks out of it.
func (tr moveTrap) catches(token int, from grid.Square) bool {
	return tr.stops[token] && !tr.area.Has(from)
}

// trapEntry is the first square where a token's straight line can stop in a trap's area.
type trapEntry struct {
	walked, token, trap int
	at                  grid.Square
}

// trapEntries are the entries of a group's lines in the traps that stop each token, the one
// reached in the fewest squares first, then by the order the tokens were asked. An area square
// nobody can stand on (a wall a group crosses) is not an entry: the next one on the line is.
func trapEntries(t grid.Terrain, starts, dests []grid.Square, traps []moveTrap) []trapEntry {
	var out []trapEntry
	for i, from := range starts {
		line := grid.Line(from, dests[i])
		for k, tr := range traps {
			if !tr.catches(i, from) {
				continue
			}
			n := slices.IndexFunc(line, func(s grid.Step) bool { return tr.area.Has(s.Square) && t.Standable(s.Square) })
			if n >= 0 {
				out = append(out, trapEntry{walked: n + 1, token: i, trap: k, at: line[n].Square})
			}
		}
	}
	slices.SortFunc(out, func(a, b trapEntry) int {
		return cmp.Or(cmp.Compare(a.walked, b.walked), cmp.Compare(a.token, b.token), cmp.Compare(a.trap, b.trap))
	})
	return out
}

// stopAtTraps cuts short the steps of a group at the traps: each trap takes the first token that
// gets to it, which stops there and enters nothing further; who stops on a square takes every
// trap that holds it (they all fire for that landing). The rest arrive.
func stopAtTraps(t grid.Terrain, steps []tokenStep, starts, dests []grid.Square, traps []moveTrap) {
	taken := make([]bool, len(traps))
	for _, e := range trapEntries(t, starts, dests, traps) {
		if steps[e.token].trapped || taken[e.trap] {
			continue
		}
		s := &steps[e.token]
		s.trapped, s.reached, s.moved, s.walked = true, e.at, grid.RangeSquares(starts[e.token], e.at), e.walked
		if e.at != dests[e.token] {
			s.stop = grid.StopMarked
		}
		for k, tr := range traps {
			taken[k] = taken[k] || tr.area.Has(e.at)
		}
	}
}

// planAlone plans the move of one token.
func planAlone(t grid.Terrain, from, to grid.Square, traps []moveTrap) movePlan {
	var stopAt grid.Squares
	for _, tr := range traps {
		if tr.catches(0, from) {
			stopAt = append(stopAt, tr.area...)
		}
	}
	st := t.MoveUntil(from, to, nil, grid.Mover{}, stopAt, math.MaxInt)
	step := tokenStep{reached: st.Reached, asked: grid.RangeSquares(from, to), moved: grid.RangeSquares(from, st.Reached), stop: st.Reason, opens: st.Opens, trapped: st.Marked}
	if st.Marked && st.Reached == to {
		step.stop = grid.StopNone // the move ends where it was asked to
	}
	if step.stop != grid.StopNone {
		step.inTheWay = squareAfter(st.Reached, to)
	}
	return movePlan{steps: []tokenStep{step}, moved: st.Reached != from, blocked: -1}
}

// squareAfter is the square the line from one square to another enters right after the first.
func squareAfter(from, to grid.Square) grid.Square {
	if line := grid.Line(from, to); len(line) > 0 {
		return line[0].Square
	}
	return from
}
