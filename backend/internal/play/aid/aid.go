// Package aid is the arithmetic of Aid's bonus to the hit point maximum, shared by the combat and a cast outside one.
package aid

// Raise is what a new Aid does to a target that already has bonusBefore from an earlier one: casts of the same spell do not
// combine, the stronger bonus applies, and the maximum (and the current hit points) rise by the difference.
func Raise(bonusBefore, amount int32) (stronger, rose int32) {
	stronger = max(bonusBefore, amount)
	return stronger, stronger - bonusBefore
}

// End is the hit points and the maximum of a target whose bonus ends: the maximum falls back (never below 1) and the current
// hit points lose only what is above it, never the last one of a target that still has some.
func End(hp, maxBefore, bonus int32) (hpAfter, maxAfter int32) {
	maxAfter = max(maxBefore-bonus, 1)
	hpAfter = hp
	if hp > 0 {
		hpAfter = max(min(hp, maxAfter), 1)
	}
	return hpAfter, maxAfter
}

// Left is the bonus a target keeps when one Aid ends: the strongest bonus of the other Aids still on it (0 for none), never
// more than the bonus it has.
func Left(bonus int32, others []int32) int32 {
	left := int32(0)
	for _, o := range others {
		left = max(left, o)
	}
	return min(bonus, left)
}
