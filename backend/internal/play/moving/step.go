package moving

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// Step is a creature that changed square: where it stood (nil when it was not on the map) and
// the stored squares it went through, the last being where it stands now.
type Step struct {
	Who  string
	From *grid.Square
	Path []grid.Square
	// Travels says the creature crossed the squares to get there: a walk or a push.
	// A jump, a teleport and a placement do not cross them.
	Travels bool
	// Lands is the stored square a creature that ends a flight comes down on, where its space enters what it covers;
	// nil for any other step.
	Lands *grid.Square
	// Ride says a mount or a dismount: one step, whatever the line between the stored squares.
	Ride bool
	// Space is what the creature takes, moved along Path; zero is one square.
	Space grid.Space
	// Was is what it took before the step, when a ride changed it; nil is Space on From.
	Was *grid.Space
	// Ground says which squares of Space the creature holds on each square of the way (grid.Terrain.Held): the
	// zero Terrain holds them all.
	Ground grid.Terrain
}

// landsIn says whether the creature came down with a square of its space in has.
func (st Step) landsIn(has func(grid.Square) bool) bool {
	return st.Lands != nil && st.Space.MoveTo(*st.Lands).Any(has)
}

// PathOf are the squares a creature goes through: the straight line for a walk, only the end for
// anything else (a jump, a push, a forced move put it there).
func PathOf(from *grid.Square, to grid.Square, line bool) []grid.Square {
	if !line || from == nil {
		return []grid.Square{to}
	}
	steps := grid.Line(*from, to)
	out := make([]grid.Square, len(steps))
	for i, st := range steps {
		out[i] = st.Square
	}
	return out
}

// SquaresIn is the number of steps on which the creature crossed or came down with a square of its space in has: a step
// counts once, whatever number of its squares are in, and a ride is one step.
func (st Step) SquaresIn(has func(grid.Square) bool) int {
	n := 0
	if st.landsIn(has) {
		n++
	}
	switch {
	case st.Ride && len(st.Path) > 0 && st.Space.MoveTo(st.Path[len(st.Path)-1]).Any(has):
		n++
	case st.Travels:
		n += st.Space.Crossed(st.From, st.Path, has)
	}
	return n
}

// Enters says whether the step brought the creature into the area has holds: a square of its space is in the area and
// none was before it. Coming down on the area is entering it.
func (st Step) Enters(has func(grid.Square) bool) bool {
	if st.landsIn(has) {
		return true
	}
	was := st.Was
	if was == nil {
		was = st.Space.Before(st.From)
	}
	return st.Space.EntersAfter(was, st.Path, has)
}
