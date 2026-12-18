package reach

import (
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Marks says, by position of a cast's targets, which the player marked as beyond the spell's reach (#1475).
type Marks []bool

// At is whether the target at index i is marked; a list shorter than the targets marks none of the rest.
func (m Marks) At(i int) bool { return i >= 0 && i < len(m) && m[i] }

// MarksOf reads the marked ids against the ids of the targets, in the order of the targets. canon writes an id as the targets
// are written. ok is false when a marked id is not one of the targets.
func MarksOf(targets, marked []string, canon func(string) (string, bool)) (m Marks, ok bool) {
	m = make(Marks, len(targets))
	for _, raw := range marked {
		id, valid := canon(raw)
		i := -1
		for k, t := range targets {
			if valid && t == id {
				i = k
			}
		}
		if i < 0 {
			return nil, false
		}
		m[i] = true
	}
	return m, true
}

// MarkHolds says a player's mark holds the cast back at the target at index i: the target is marked, it is not the caster, the
// spell has a range to hold (Self, Touch or ranged: reachOf) and no attack roll (a spell attack has its own rule), and the
// target is held to the range (link.Spell.HoldsToRange). The caller reads it only where no distance is known, for a player.
func MarkHolds(sp link.Spell, i int, marked, isCaster bool) bool {
	if !marked || isCaster || sp.AttackType != "" || !sp.HoldsToRange(i) {
		return false
	}
	_, limited := Of(sp.RangeKind, sp.RangeFt, sp.ReachFt, sp.Area)
	return limited && (sp.RangeKind != rules.RangeSelf || sp.ReachFt > 0)
}
