package cutting

// Step is the total of a roll before and after the die of one bard.
type Step struct{ Before, After int32 }

// Chain is what the line of each bard of a group reads, for the dice in the order the bards answered. A check or an attack
// comes to end with every die off it, so each bard's After is the next one's Before and the last one's After is end. A damage
// starts from the roll (rolled, never below 0): each bard takes its die off what the one before left, and the last one ends on
// end, what landed: the pending damage as it is kept, with whatever changed it by then after the dice (SRD 5.1: halving,
// resistance, vulnerability). A player's character's resistance or vulnerability is applied later, when the master applies
// the damage, so it is not in end.
func Chain(damage bool, rolled, end int32, dice []int32) []Step {
	steps := make([]Step, len(dice))
	if !damage {
		for i := len(dice) - 1; i >= 0; i-- {
			steps[i] = Step{Before: end + dice[i], After: end}
			end += dice[i]
		}
		return steps
	}
	left := max(rolled, 0)
	for i, d := range dice {
		steps[i] = Step{Before: left, After: max(left-d, 0)}
		left = steps[i].After
	}
	if n := len(steps); n > 0 {
		steps[n-1].After = end
	}
	return steps
}
