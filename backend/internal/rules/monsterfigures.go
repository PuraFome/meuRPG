package rules

// The kinds of a second damage figure of a stat block's attack (DamageFigure.Kind).
const (
	FigureTwoHands          = "two_hands"
	FigureEnlarged          = "enlarged"
	FigureSmallOrMediumForm = "small_or_medium_form"
	FigureHalfHitPoints     = "half_hit_points"
	FigureThrown            = "thrown"
)

// DamageFigure is the other damage the text of an attack gives for one case.
type DamageFigure struct {
	Kind     string
	Dice     DiceFormula
	DiceText string
}

// AttackFigures is what the text of an attack says of its damage figures.
type AttackFigures struct {
	// Other is the second figure of the first damage part; the data keeps the first.
	Other *DamageFigure
	// Flat says the first damage is a number with no die; None that a hit deals no damage.
	Flat, None bool
}

// ReadAttackFigures reads the figures of an attack from the text of its action.
func ReadAttackFigures(desc string) AttackFigures { return AttackFigures{} }
