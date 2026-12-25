// Package conditions adds conditions to a combatant's list and takes them off it.
package conditions

import "slices"

const exhaustion = "condition:exhaustion"

// With adds the conditions the list does not have, and returns the new list and the ones it added.
func With(have, add []string) (all, added []string) {
	all = slices.Clone(have)
	for _, key := range add {
		if !slices.Contains(all, key) {
			all, added = append(all, key), append(added, key)
		}
	}
	return all, added
}

// Without takes the conditions away from the list.
func Without(have, remove []string) []string {
	return slices.DeleteFunc(slices.Clone(have), func(k string) bool { return slices.Contains(remove, k) })
}

// A condition of a combatant is given by a lasting effect, stands by itself, or both.
// own lists the ones that are both: the effect's end leaves them.

// Standing are the conditions that stand by themselves: those no effect gives, and those of own.
func Standing(have, effect, own []string) []string {
	return slices.DeleteFunc(slices.Clone(have), func(k string) bool { return slices.Contains(effect, k) && !slices.Contains(own, k) })
}

// Own is what own holds once the list is have: what it held and what a source gives (given), less what a source takes
// (taken), among the conditions an effect gives. Exhaustion has its levels and is never there.
func Own(have, effect, own, given, taken []string) []string {
	out := []string{}
	for _, k := range have {
		if k != exhaustion && slices.Contains(effect, k) && !slices.Contains(taken, k) && (slices.Contains(own, k) || slices.Contains(given, k)) {
			out = append(out, k)
		}
	}
	return out
}

// Drop takes the conditions of a source that ended off the list: one an effect gives stays.
func Drop(have, effect, taken []string) []string {
	return slices.DeleteFunc(slices.Clone(have), func(k string) bool { return slices.Contains(taken, k) && !slices.Contains(effect, k) })
}

// Listed is a combatant's list as it is answered: in the order of the SRD's list of conditions, which is that of the keys.
func Listed(list []string) []string {
	out := slices.Clone(list)
	slices.Sort(out)
	return out
}
