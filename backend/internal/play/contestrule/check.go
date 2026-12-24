// Package contestrule is the plain part of the contests and special actions of a combat (SRD 5.1, "Contests"): the values the
// tables keep and how the API spells them, the circumstances behind a check, what a check reads of a combatant and the line
// an event leaves in the log.
package contestrule

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Numbers is what a combatant adds to a check, and its passive score for the skills
// that have one.
type Numbers struct {
	Bonus int
	// Known is false for a combatant with no number for the check (a basic-sheet NPC made
	// by hand): it rolls the d20 plus 0 and the master's log says so.
	Known bool
	// Reliable says Reliable Talent counts a low d20 of this check as 10 (the check adds the proficiency bonus).
	Reliable bool
	Passive  int
	// HasPassive says Passive is the sheet's or the stat block's; without one a passive
	// Perception is 10 plus the bonus.
	HasPassive bool
}

// PassivePerceptionOf is a combatant's passive Wisdom (Perception) with the circumstances
// that give its Perception advantage or disadvantage counted (SRD 5.1, "Passive Checks").
func PassivePerceptionOf(n Numbers, mode combat.CheckMode) int {
	if n.HasPassive {
		return n.Passive + modeShift(mode)
	}
	return combat.PassivePerceptionOf(n.Bonus, mode)
}

func modeShift(m combat.CheckMode) int {
	return combat.PassivePerceptionOf(0, m) - combat.PassivePerceptionOf(0, combat.CheckNormal)
}

// WithCondition is the conditions with one more, or the same list when it is there already.
func WithCondition(conditions []string, key string) []string {
	if slices.Contains(conditions, key) {
		return conditions
	}
	return append(slices.Clone(conditions), key)
}

// WithoutCondition is the conditions without one.
func WithoutCondition(conditions []string, key string) []string {
	return slices.DeleteFunc(slices.Clone(conditions), func(k string) bool { return k == key })
}
