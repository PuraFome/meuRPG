// Package rollmarks is what a rolled die keeps besides its face, over plain values: the die an effect
// adds to a roll, the lowest number a d20 counts as and the number it counted as, and the die Lucky
// or a reroll rule rolled again.
package rollmarks

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// Die is a die an effect adds to or takes from a roll, with the face it showed.
type Die struct {
	Key   string `json:"key"`
	Faces int    `json:"faces"`
	Sign  int    `json:"sign"`
	Face  int    `json:"face,omitempty"`
	// Hidden says the master keeps the effect from the players (RN-10).
	Hidden bool `json:"hidden,omitempty"`
	// Once, EffectID and CharacterID say the die is spent by the roll (Guidance, Resistance), and
	// which effect of which character goes with it; they are not kept in the events.
	Once        bool   `json:"-"`
	EffectID    string `json:"-"`
	CharacterID string `json:"-"`
	// ManeuverResource says the die is a table maneuver's, and the resource a use of which the roll spends.
	ManeuverResource string `json:"-"`
}

// CountedFace is the d20 a check counts: the face, or the floor of the check for a face below it.
func CountedFace(face int, f Floor) int {
	return max(face, f.Value)
}

// CountedAs is the number to tell when Reliable Talent changed the d20 that counts, 0 when it counted as it came up.
func CountedAs(face, counted int) int32 {
	if counted == face {
		return 0
	}
	return clamp(counted, 0, 20)
}

// Floor is the lowest number the d20 of a roll counts as, and the content key of the feature that gives it.
// The zero value is no floor.
type Floor struct {
	Value  int
	Source string
}

// Reroll is the die Lucky rolled again: its index in the faces in the order rolled, the 1 it
// showed and the new face. An attack's event keeps it, so the log still says "Sortudo: 1 → 14"
// after a reload.
//
// A d20 a reroll rule of the table's features rolled again (held_reroll.go) is carried the same way, since the two never
// meet in one roll: Source is then the rule's feature (the Reroll's source key), and Resource and Cost the uses it
// spent, which the undo of the attack or the cast gives back. All three are empty for Lucky's.
type Reroll struct {
	Index    int32  `json:"index"`
	From     int32  `json:"from"`
	To       int32  `json:"to"`
	Source   string `json:"source,omitempty"`
	Resource string `json:"resource,omitempty"`
	Cost     int32  `json:"cost,omitempty"`
}

// Proto is the reroll as a DiceRoll lists it: none for a nil reroll (no question, or the 1 kept).
func (r *Reroll) Proto() []*playv1.Reroll {
	if r == nil {
		return nil
	}
	source := link.LuckyTrait
	if r.Source != "" {
		source = r.Source
	}
	return []*playv1.Reroll{{Index: r.Index, From: r.From, To: r.To, SourceKey: source}}
}

// LuckyIndexOf is the die of a lucky attacker's roll that shows a 1, the one Lucky would roll
// again: nil when none does, or when the attacker is not lucky.
func LuckyIndexOf(faces []int, lucky bool) *int32 {
	if !lucky {
		return nil
	}
	i := slices.Index(faces, 1)
	if i < 0 {
		return nil
	}
	return new(clamp(i, 0, 1))
}

// AutoLucky rolls again, with d20, the first of the faces that shows a 1 when the roller is lucky,
// and gives the new faces and what Lucky did; the faces as they were and nil when nothing was
// rolled again. The new face stands, even another 1.
func AutoLucky(faces []int, lucky bool, d20 func() (int, error)) ([]int, *Reroll, error) {
	at := LuckyIndexOf(faces, lucky)
	if at == nil {
		return faces, nil, nil
	}
	face, err := d20()
	if err != nil {
		return nil, nil, err
	}
	out := slices.Clone(faces)
	out[*at] = face
	return out, &Reroll{Index: *at, From: 1, To: clamp(face, 1, 20)}, nil
}

// clamp is v within lo and hi.
func clamp(v, lo, hi int) int32 {
	return conv.Int32(min(max(v, lo), hi))
}
