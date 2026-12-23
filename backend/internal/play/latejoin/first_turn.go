package latejoin

import (
	"encoding/json"
	"fmt"
)

// Came is a combatant that got its initiative from a roll in a running fight that started no turn. Ahead says its
// place was still to come in the round of the roll.
type Came struct {
	ID    string `json:"id"`
	Ahead bool   `json:"ahead,omitempty"`
}

// Mark is Came with the round of the roll.
type Mark struct {
	Came
	Round int32
}

// Marks reads the stored events of the rolls, newest first: by combatant, the newest one that gave it its initiative.
func Marks(events [][]byte) (map[string]Mark, error) {
	out := map[string]Mark{}
	for _, payload := range events {
		var ev struct {
			Round    int32 `json:"round"`
			LateRoll Roll  `json:"late_roll"`
		}
		if err := json.Unmarshal(payload, &ev); err != nil {
			return nil, fmt.Errorf("read an initiative rolled in the fight: %w", err)
		}
		for _, c := range ev.LateRoll.Came {
			if _, newer := out[c.ID]; !newer {
				out[c.ID] = Mark{Came: c, Round: ev.Round}
			}
		}
	}
	return out, nil
}

// When is when the first turn of one that rolled in a running fight comes: the numbers of the FirstTurn enum.
const (
	NoFirstTurn int32 = iota
	ThisRound
	NextRound
)

// First says when the first turn comes, in the round now running. mine is the place of its group in the order and turn
// that of the group on turn (-1 when nobody is); inTurn says it is in the turn that runs.
func (m Mark) First(round int32, mine, turn int, inTurn bool) int32 {
	first := m.Round
	if !m.Ahead {
		first++
	}
	switch {
	case inTurn || round > first:
		return NoFirstTurn
	case round < first:
		return NextRound
	case turn >= mine: // its place went by
		return NoFirstTurn
	}
	return ThisRound
}
