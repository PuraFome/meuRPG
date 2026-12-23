// Package castrow is what the row of a cast made outside a combat keeps, over plain values: its audience, the timed
// duration of its spell, the rest that ends it and the dice faces.
package castrow

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// Audience is the audience a cast keeps (RN-10), from the one it has and the scene now: the players in either. A nil list
// is none kept, and stays so; a scene open to everyone keeps none. An empty list is nobody, and is not nil. A cast being
// made has an empty one.
func Audience(kept []string, everyone bool, inScene []string) []string {
	if kept == nil || everyone {
		return nil
	}
	out := append(append([]string{}, kept...), inScene...)
	slices.Sort(out)
	return slices.Compact(out)
}

// Outside says the user is out of the audience of a cast: the one it keeps or, with none kept, the one of the scene open
// now, which the caller reads (outsideNow).
func Outside(kept []string, userID string, outsideNow bool) bool {
	if kept == nil {
		return outsideNow
	}
	return !slices.Contains(kept, userID)
}

// Duration is the timed duration a cast records: nil when the spell has none.
func Duration(osp link.OutsideSpell) *int32 {
	if osp.DurationSeconds <= 0 {
		return nil
	}
	return new(conv.Int32(min(osp.DurationSeconds, 1<<30)))
}

// Rest is the rest that ends the spell, nil for none.
func Rest(osp link.OutsideSpell) *string {
	if osp.RestEnds == "" {
		return nil
	}
	return &osp.RestEnds
}

// Faces are the faces a cast rolled, never nil.
func Faces(f []int32) []int32 {
	if f == nil {
		return []int32{}
	}
	return f
}
