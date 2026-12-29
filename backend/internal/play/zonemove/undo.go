package zonemove

import "slices"

// Undo is what the undo of a move by hand puts back, in the form the move's event keeps it. HP is a creature's hit
// points as the combat keeps them.
type Undo[HP any] struct {
	Place
	// HP, Conditions and Economy are what the creatures the move changed had before it.
	HP         map[string]HP       `json:"hp,omitempty"`
	Conditions map[string][]string `json:"conditions,omitempty"`
	Economy    map[string]Economy  `json:"economy,omitempty"`
	// Effects, Pendings and Windows are the effects, the damages and the questions the move opened.
	Effects  []string `json:"effects,omitempty"`
	Pendings []string `json:"pending_ids,omitempty"`
	Windows  []string `json:"window_ids,omitempty"`
	// Left are the hit points it left, for who it has hit points to put back.
	Left map[string]HP `json:"left,omitempty"`
	// Marked are the marks an action's catches wrote, which moved no area of their own, and Answered the question this
	// is the answer to.
	Marked   []Mark `json:"marked,omitempty"`
	Answered string `json:"answered,omitempty"`
}

// Mark is the turn an area caught a creature on.
type Mark struct {
	Zone string `json:"zone_id"`
	Who  string `json:"who"`
	Turn string `json:"turn"`
	Was  string `json:"was,omitempty"` // the mark this one took the place of
}

// Economy is the action and the bonus action of a creature.
type Economy struct {
	Action bool `json:"action_used,omitempty"`
	Bonus  bool `json:"bonus_action_used,omitempty"`
}

// Creature is what a move may change of a creature. HP is nil for one whose hit points the combat does not hold.
type Creature[HP any] struct {
	ID         string
	HP         *HP
	Conditions []string
	Economy    Economy
}

// Changed is the undo of a move from the place: of each creature, what it had before and has no longer. A creature
// that is gone after the move has nothing to put back.
func Changed[HP any](place Place, before, after []Creature[HP], same func(a, b HP) bool) *Undo[HP] {
	u := &Undo[HP]{Place: place, HP: map[string]HP{}, Left: map[string]HP{}, Conditions: map[string][]string{}, Economy: map[string]Economy{}}
	for _, was := range before {
		at := slices.IndexFunc(after, func(c Creature[HP]) bool { return c.ID == was.ID })
		if at < 0 {
			continue
		}
		now := after[at]
		if was.HP != nil && now.HP != nil && !same(*was.HP, *now.HP) {
			u.HP[was.ID], u.Left[was.ID] = *was.HP, *now.HP
		}
		if !slices.Equal(was.Conditions, now.Conditions) {
			u.Conditions[was.ID] = append([]string{}, was.Conditions...)
		}
		if was.Economy != now.Economy {
			u.Economy[was.ID] = was.Economy
		}
	}
	return u
}

// Opened are the ids that are there after the move and were not before it.
func Opened(before, after []string) []string {
	return slices.DeleteFunc(slices.Clone(after), func(id string) bool { return slices.Contains(before, id) })
}

// Nothing says the areas changed nothing and opened nothing.
func (u *Undo[H]) Nothing() bool {
	return len(u.HP)+len(u.Left)+len(u.Conditions)+len(u.Economy)+len(u.Effects)+len(u.Marked)+len(u.Windows)+len(u.Pendings) == 0
}
