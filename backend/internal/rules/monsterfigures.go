package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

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

// figureRe is a damage figure with the words that say when it holds; figureKinds says which kind those words are.
var figureRe = regexp.MustCompile(`\d+ \(([0-9d +\-]+)\) [a-z]+ damage (if (?:used|wielded) with two hands|while enlarged|in Small or Medium form|if the swarm has half of its hit points or fewer|at range)`)

var figureKinds = map[string]string{
	"if used with two hands":                           FigureTwoHands,
	"if wielded with two hands":                        FigureTwoHands,
	"while enlarged":                                   FigureEnlarged,
	"in Small or Medium form":                          FigureSmallOrMediumForm,
	"if the swarm has half of its hit points or fewer": FigureHalfHitPoints,
	"at range": FigureThrown,
}

// ReadAttackFigures reads the figures of an attack from the text of its action: what follows "Hit:". A text with no
// "Hit:" is no attack and has none. A figure that needs a spell (shillelagh) is read in the text by the master.
func ReadAttackFigures(desc string) AttackFigures {
	_, hit, ok := strings.Cut(desc, "Hit:")
	if !ok {
		return AttackFigures{}
	}
	hit = strings.TrimSpace(hit)
	f := AttackFigures{Flat: flatDamageRe.MatchString(hit)}
	f.None = !f.Flat && !damageChainRe.MatchString(hit)
	if m := figureRe.FindStringSubmatch(hit); m != nil {
		text := strings.ReplaceAll(m[1], " ", "")
		if dice, ok := ParseDice(text); ok {
			f.Other = &DamageFigure{Kind: figureKinds[m[2]], Dice: dice, DiceText: text}
		}
	}
	return f
}

// firstDamageRe is the first damage a hit's text states: its number, with its dice when it has them.
var firstDamageRe = regexp.MustCompile(`Hit: (\d+(?: \([0-9d +\-]+\))?)`)

// writeDamageBonus writes a damage bonus into an attack's text: the first figure reads dice, which are the first damage
// part with the bonus in, and the second figure gets the same bonus, each with its average. The second figure is read
// from the text (ReadAttackFigures), and no line of the text may be at odds with the dice the attack rolls.
func writeDamageBonus(desc, dice string, bonus int) string {
	if m := figureRe.FindStringSubmatchIndex(desc); m != nil {
		second := addDiceBonus(strings.ReplaceAll(desc[m[2]:m[3]], " ", ""), bonus)
		if text, ok := damageText(second); ok {
			desc = desc[:m[0]] + strings.TrimSuffix(text, ")") + desc[m[3]:]
		}
	}
	if m := firstDamageRe.FindStringSubmatchIndex(desc); m != nil {
		if text, ok := damageText(dice); ok {
			desc = desc[:m[2]] + text + desc[m[3]:]
		}
	}
	return desc
}

// damageText is a damage as the SRD writes it, "7 (1d8 + 3)", or the number alone for a flat one.
func damageText(dice string) (string, bool) {
	f, ok := ParseDice(dice)
	if !ok {
		return "", false
	}
	if f.Count == 0 {
		return strconv.Itoa(f.Bonus), true
	}
	spaced := strings.NewReplacer("+", " + ", "-", " - ").Replace(dice)
	return fmt.Sprintf("%d (%s)", max(f.Count*(f.Sides+1)/2+f.Bonus, 0), spaced), true
}
