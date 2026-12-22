package moving

import "github.com/PuraFome/meuRPG/backend/internal/rules/grid"

// Step is a creature that changed square: where it stood (nil when it was not on the map) and
// the squares it went through, the last being where it stands now.
type Step struct {
	Who  string
	From *grid.Square
	Path []grid.Square
	// Travels says the creature crossed the squares to get there: a walk or a push.
	// A jump, a teleport and a placement do not cross them.
	Travels bool
	// Lands is the square a creature that ends a flight comes down on, which it enters there; nil for any other step.
	Lands *grid.Square
}

// Traveled are the squares the creature crossed, the last being where it stands now.
// It crossed none when the step did not travel.
func (st Step) Traveled() []grid.Square {
	if !st.Travels || st.From == nil || len(st.Path) == 0 {
		return nil
	}
	steps := grid.Line(*st.From, st.Path[len(st.Path)-1])
	out := make([]grid.Square, len(steps))
	for i, step := range steps {
		out[i] = step.Square
	}
	return out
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

// SquaresIn is the number of squares the creature crossed or came down on that has holds.
func (st Step) SquaresIn(has func(grid.Square) bool) int {
	n := 0
	if st.Lands != nil && has(*st.Lands) {
		n++
	}
	for _, sq := range st.Traveled() {
		if has(sq) {
			n++
		}
	}
	return n
}

// Enters says whether the step brought the creature into the area has holds: one of its squares is in the area and the one
// before it was not. Coming down on the area is entering it.
func (st Step) Enters(has func(grid.Square) bool) bool {
	if st.Lands != nil && has(*st.Lands) {
		return true
	}
	prev := st.From
	for _, sq := range st.Path {
		if has(sq) && (prev == nil || !has(*prev)) {
			return true
		}
		prev = &sq
	}
	return false
}
