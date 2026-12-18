package reach

import (
	"fmt"
	"slices"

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
// spell has a range to hold (Self with a reach, Touch or ranged: reachOf), no attack roll (a spell attack has its own rule) and
// no area target (the SRD measures an area's range to its point of origin, not to each creature in it), and the target is held to
// the range (link.Spell.HoldsToRange). The caller reads it only where no distance is known, for a player.
func MarkHolds(sp link.Spell, i int, marked, isCaster bool) bool {
	if !marked || isCaster || sp.AreaTarget || sp.AttackType != "" || !sp.HoldsToRange(i) {
		return false
	}
	_, limited := Of(sp.RangeKind, sp.RangeFt, sp.ReachFt, sp.Area)
	return limited && (sp.RangeKind != rules.RangeSelf || sp.ReachFt > 0)
}

// NotFound is what ReadTargets answers for an id that names no character.
const NotFound = "not found"

// ReadTargets reads the target ids of a cast (canonical, no more than most, none repeated) and the marks among them. It
// answers "" for a good list, NotFound for an id that is not a character's, and else the reason the list is refused.
func ReadTargets(raw, beyond []string, most int, canon func(string) (string, bool)) ([]string, Marks, string) {
	if len(raw) > most {
		return nil, nil, fmt.Sprintf("target_ids must have at most %d entries", most)
	}
	var ids []string
	for i, r := range raw {
		id, ok := canon(r)
		if !ok {
			return nil, nil, NotFound
		}
		if slices.Contains(ids, id) {
			return nil, nil, fmt.Sprintf("target_ids[%d] repeats a character", i)
		}
		ids = append(ids, id)
	}
	marks, ok := MarksOf(ids, beyond, canon)
	if !ok {
		return nil, nil, "beyond_reach_ids must be among the target_ids"
	}
	return ids, marks, ""
}
