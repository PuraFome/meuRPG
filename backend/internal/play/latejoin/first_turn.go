package latejoin

// When is when the first turn of one that rolled in a running fight comes: the numbers of the FirstTurn enum.
const (
	NoFirstTurn int32 = iota
	ThisRound
	NextRound
)

// First says when the first turn comes.
func First(ahead bool, rolled, round int32, mine, turn int, inTurn bool) int32 {
	return NoFirstTurn
}
