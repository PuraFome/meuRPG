// Package beside says who stands beside whom in a combat without a map (RN-25): the fact an event
// keeps, and what the facts of a combat's events add up to, over plain values.
package beside

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Pair is two combatants within 5 ft of each other. An event keeps them as they came (the one that did it
// first); State keys them with the smaller ID first.
type Pair [2]string

// PairOf is the pair of a and b.
func PairOf(a, b string) Pair {
	if b < a {
		a, b = b, a
	}
	return Pair{a, b}
}

// Fact is what one event says, the "beside" of its payload. It is read in this order: On, then
// Off, then Fell. An event without one says nothing.
type Fact struct {
	On  []Pair `json:"on,omitempty"`
	Off []Pair `json:"off,omitempty"`
	// Fell are the combatants that dropped to 0 hit points: every pair of theirs goes.
	Fell []string `json:"fell,omitempty"`
	// New says an attack or a cast put on a pair that was not on before.
	New bool `json:"new,omitempty"`
}

// Event is one stored event as far as this reading needs it.
type Event struct {
	ID, Kind string
	// Fact is the JSON of the event's "beside", nil when it has none.
	Fact []byte
	// Undone and UndoneAlso are what an undo event took back (UndoneAlso a JSON list).
	Undone     string
	UndoneAlso []byte
}

// The kinds of event that change the reading without saying a Fact.
const (
	// KindUndone takes events back, and so does KindPartRemoved: the roll of the damage a part was taken out of.
	KindUndone      = "action_undone"
	KindPartRemoved = "damage_part_removed"
	// KindTurnEnded ends what was new.
	KindTurnEnded = "turn_ended"
)

// State is who stands beside whom: the pairs that are on, true for one that is new.
type State map[Pair]bool

// Fold reads the events of a combat, oldest first, leaving out the ones an undo took back.
func Fold(events []Event) (State, error) {
	undone, err := takenBack(events)
	if err != nil {
		return nil, err
	}
	s := State{}
	for _, e := range events {
		switch {
		case undone[e.ID]:
		case e.Kind == KindTurnEnded:
			for p := range s {
				s[p] = false
			}
		case len(e.Fact) > 0:
			var f Fact
			if err := json.Unmarshal(e.Fact, &f); err != nil {
				return nil, fmt.Errorf("read what event %s says of who is beside: %w", e.ID, err)
			}
			s.apply(f)
		}
	}
	return s, nil
}

func takenBack(events []Event) (map[string]bool, error) {
	undone := map[string]bool{}
	for _, e := range events {
		if e.Kind != KindUndone && e.Kind != KindPartRemoved {
			continue
		}
		undone[e.Undone] = true
		var also []string
		if len(e.UndoneAlso) > 0 {
			if err := json.Unmarshal(e.UndoneAlso, &also); err != nil {
				return nil, fmt.Errorf("read what undo %s took back: %w", e.ID, err)
			}
		}
		for _, id := range also {
			undone[id] = true
		}
	}
	return undone, nil
}

func (s State) apply(f Fact) {
	for _, p := range f.On {
		p = PairOf(p[0], p[1])
		if _, had := s[p]; !had {
			s[p] = f.New
		}
	}
	for _, p := range f.Off {
		delete(s, PairOf(p[0], p[1]))
	}
	for _, id := range f.Fell {
		for _, p := range s.PairsOf(id) {
			delete(s, p)
		}
	}
}

// Has says a and b stand beside each other.
func (s State) Has(a, b string) bool {
	_, ok := s[PairOf(a, b)]
	return ok
}

// New says a and b stand beside each other since an attack or a cast of the turn now.
func (s State) New(a, b string) bool { return s[PairOf(a, b)] }

// PairsOf are the pairs of a combatant, in the order of the IDs.
func (s State) PairsOf(id string) []Pair {
	var out []Pair
	for p := range s {
		if p[0] == id || p[1] == id {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Pair) int { return slices.Compare(a[:], b[:]) })
	return out
}

// Other is the combatant of the pair that is not id.
func (p Pair) Other(id string) string {
	if p[0] == id {
		return p[1]
	}
	return p[0]
}

// Among keeps the pairs whose two combatants are in sides and on opposite ones: sides holds the
// side of each combatant that is still in the combat and not defeated.
func (s State) Among(sides map[string]string) State {
	out := State{}
	for p, fresh := range s {
		a, aIn := sides[p[0]]
		b, bIn := sides[p[1]]
		if aIn && bIn && a != b {
			out[p] = fresh
		}
	}
	return out
}

// Fighter is a combatant as these readings need it.
type Fighter struct {
	ID, Side string
	Defeated bool
	// Hidden keeps it from the players' screens; User is the player who plays it, "" for none.
	Hidden bool
	User   string
}

// Watchers are the players whose view changed when the pairs of id with the changed fighters did: each
// who plays one end of such a pair and sees the other (RN-10).
func Watchers(id string, changed []string, fighters []Fighter) []string {
	at := slices.IndexFunc(fighters, func(f Fighter) bool { return f.ID == id })
	var out []string
	for _, o := range fighters {
		if at < 0 || !slices.Contains(changed, o.ID) {
			continue
		}
		for _, end := range [][2]Fighter{{fighters[at], o}, {o, fighters[at]}} {
			if end[0].User != "" && !end[1].Hidden && !slices.Contains(out, end[0].User) {
				out = append(out, end[0].User)
			}
		}
	}
	return out
}

// Sides holds the side of each fighter that is not defeated (Among).
func Sides(fighters []Fighter) map[string]string {
	out := make(map[string]string, len(fighters))
	for _, f := range fighters {
		if !f.Defeated {
			out[f.ID] = f.Side
		}
	}
	return out
}

// Left are the fighters of the other side the mover was beside, in the order of fighters; nil for no fact.
func (f *Fact) Left(mover string, fighters []Fighter) []string {
	if f == nil {
		return nil
	}
	sides := Sides(fighters)
	var out []string
	for _, o := range fighters {
		if side, in := sides[o.ID]; in && side != sides[mover] && slices.ContainsFunc(f.Off, func(p Pair) bool { return PairOf(p[0], p[1]) == PairOf(mover, o.ID) }) {
			out = append(out, o.ID)
		}
	}
	return out
}

// LeftAmong is Left among the combatants a caller reads (RN-10).
func (f *Fact) LeftAmong(mover string, read []*playv1.Combatant) []string {
	fighters := make([]Fighter, len(read))
	for i, c := range read {
		fighters[i] = Fighter{ID: c.GetId(), Side: c.GetSide().String(), Defeated: c.GetDefeated()}
	}
	return f.Left(mover, fighters)
}

// Fallen are those who had hit points before and have none now, in the order of the IDs.
func Fallen[T any](before, now map[string]T, hp func(T) int32) []string {
	var out []string
	for id, was := range before {
		if is, ok := now[id]; ok && hp(was) > 0 && hp(is) == 0 {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// WithFell is the fact, which may be nil, saying also who fell.
func (f *Fact) WithFell(fell []string) *Fact {
	out := Fact{}
	if f != nil {
		out = *f
	}
	out.Fell = fell
	return &out
}

// Melee is what an attack from within 5 ft says: the attacker stands beside each target, New when one of
// them it was not beside. Nil with no target.
func (s State) Melee(attacker string, targets []string) *Fact {
	if len(targets) == 0 {
		return nil
	}
	f := &Fact{}
	for _, t := range targets {
		f.On = append(f.On, Pair{attacker, t})
		f.New = f.New || !s.Has(attacker, t)
	}
	return f
}

// Leaves is what a creature that goes away from where it stood says; nil when it was beside nobody.
func (s State) Leaves(id string) *Fact {
	var f *Fact
	for _, p := range s.PairsOf(id) {
		if f == nil {
			f = &Fact{}
		}
		f.Off = append(f.Off, Pair{id, p.Other(id)})
	}
	return f
}

// Listed is the master's list of who stands beside id, among the fighters of the other side of side: the
// ones listed are on and the rest off. changed are those for whom it differs from now; with none the fact
// is nil.
func (s State) Listed(id, side string, listed []string, fighters []Fighter) (fact *Fact, changed []string) {
	f := &Fact{}
	for _, o := range fighters {
		if o.Side == side {
			continue
		}
		on := slices.Contains(listed, o.ID)
		if on {
			f.On = append(f.On, Pair{id, o.ID})
		} else {
			f.Off = append(f.Off, Pair{id, o.ID})
		}
		if on != s.Has(id, o.ID) {
			changed = append(changed, o.ID)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	return f, changed
}

// With is the state with a and b beside each other, or not; s itself is left as it is.
func (s State) With(a, b string, on bool) State {
	out := maps.Clone(s)
	if out == nil {
		out = State{}
	}
	if !on {
		delete(out, PairOf(a, b))
	} else if _, had := out[PairOf(a, b)]; !had {
		out[PairOf(a, b)] = false
	}
	return out
}
