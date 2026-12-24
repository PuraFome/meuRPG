package rules

import (
	"regexp"
	"strings"
)

// HitText is what the words after "Hit:" of an attack say once the plan's parts are out: the damage and its
// figures, the saving throw with its condition, duration and repeat, and the grapple with its size, restraint
// and limit.
type HitText struct {
	// More says the text says more than those parts: the card shows the SRD's words.
	More bool
	// After says there is something after the hit that the app does not resolve: the master is reminded of it.
	// Another figure of the damage, a choice in place of the damage, what happens only to an object nobody wears or
	// carries, and whom the save is for (a size limit, an exclusion) are More and not After.
	After bool
}

// hitDamage is one damage of a hit's text, "7 (1d8 + 3) piercing damage" or "1 piercing damage".
const hitDamage = `\d+(?: \([0-9d +\-]+\))? [a-z]+ damage`

var (
	hitFigureRe      = regexp.MustCompile(`,? (?:or )?` + figureRe.String() + `(?: to make a melee attack)?`)
	hitDamageChainRe = regexp.MustCompile(`^` + hitDamage + `(?: in melee)?(?:,? plus ` + hitDamage + `)*`)
	// hitSaveRes are the words of the saving throw the plan holds; cutHitCondition takes out the words that give its condition.
	hitSaveRes = []*regexp.Regexp{
		regexp.MustCompile(`(?:[Tt]he target )?must (?:succeed on|make)(?: on)? a DC \d+ [A-Z][a-z]+ saving throw`),
		regexp.MustCompile(`,? taking ` + hitDamage + ` on a failed save, or half as much damage on a successful one`),
		regexp.MustCompile(`\bor take ` + hitDamage),
		regexp.MustCompile(`The (?:target|creature) can repeat the saving throw at the end of each of its turns, ending the effect on itself on a success`),
	}
	// hitGrappleRes are the words of a grapple: its size, the restraint that comes with it and how many it holds.
	hitGrappleRes = []*regexp.Regexp{
		regexp.MustCompile(`(?:[Tt]he target|it) is grappled \(escape DC \d+\)`),
		regexp.MustCompile(`The creature is grappled \(escape DC \d+\)`),
		regexp.MustCompile(`If the target is (?:a )?(?:[A-Z][a-z]+ or smaller)(?: creature)?,`),
		regexp.MustCompile(`if it is a [A-Z][a-z]+ or smaller creature`),
		regexp.MustCompile(`and the [a-z]+ doesn't have two other creatures grappled`),
		regexp.MustCompile(`if the [a-z]+ isn't already (?:constricting|grappling) a creature`),
		regexp.MustCompile(`and restrained until the grapple ends`),
		regexp.MustCompile(`and the target is restrained until this grapple ends`),
		regexp.MustCompile(`Until (?:this|the) grapple ends, the (?:target|creature) is restrained`),
		regexp.MustCompile(`,? and the [a-z]+ can't [a-z]+(?: (?:its|the same) [a-z]+ on)? another target`),
		regexp.MustCompile(`Until this grapple ends, the [a-z]+ can't use its [a-z]+ on another target`),
		regexp.MustCompile(`The [a-z]+ has [a-z]+ [a-z]+, each of which can grapple (?:only )?one target`),
	}
	// hitOtherDamageRes are words about the damage that are not a figure the plan holds, and a choice in place of it.
	hitOtherDamageRes = []*regexp.Regexp{
		regexp.MustCompile(`or ` + hitDamage + ` with shillelagh`),
		regexp.MustCompile(`plus \d+ \([0-9d +\-]+\) [a-z]+ or [a-z]+ damage \([a-z]+'s choice\)`),
		regexp.MustCompile(`If the [a-z]+ scores a critical hit, it rolls damage dice three times, instead of twice`),
		regexp.MustCompile(`Instead of dealing damage, the [a-z]+ can grapple the target \(escape DC \d+\)`),
	}
	// hitObjectRe is what a hit does to an object nobody wears or carries: nothing happens to a creature.
	hitObjectRe = regexp.MustCompile(`If the target is a flammable object that isn't being worn or carried, [^.]*`)
	// hitSaveForRe says whom the save is asked of: a size limit, or the creatures it leaves out.
	hitSaveForRe = regexp.MustCompile(`If the target is a (?:[A-Z][a-z]+ or smaller )?creature(?: other than an? [a-z]+(?: or (?:an? )?[a-z]+)?)?,`)
	// hitFillerRe is what is left of a sentence once its parts are out: joining words and marks.
	hitFillerRe = regexp.MustCompile(`If the target is a creature\b|\b(?:and|or|it|the target|Until this grapple ends)\b|[\s.,/]+`)
)

// ReadHitText reads an attack's text against its plan. A text with no "Hit:" says nothing more.
func ReadHitText(p ActionPlan) HitText {
	left := hitTextLeft(p)
	after := hitObjectRe.ReplaceAllString(cutHitParts(left, hitOtherDamageRes), "")
	if p.Save != nil {
		after = hitSaveForRe.ReplaceAllString(after, "")
	}
	return HitText{More: saysSomething(left), After: saysSomething(after)}
}

// hitTextLeft is the text of the hit with the plan's parts cut out.
func hitTextLeft(p ActionPlan) string {
	_, hit, ok := strings.Cut(p.Text, "Hit:")
	if !ok {
		return ""
	}
	left := strings.TrimSpace(strings.ReplaceAll(hit, "\n", " / "))
	if p.Figures.Other != nil {
		if m := hitFigureRe.FindStringIndex(left); m != nil {
			left = left[:m[0]] + left[m[1]:]
		}
	}
	left = hitDamageChainRe.ReplaceAllString(left, "")
	if p.Save != nil {
		left = cutHitParts(left, hitSaveRes)
		left = cutHitCondition(left, p.Save)
	}
	if p.HitCondition != nil {
		left = cutHitParts(left, hitGrappleRes)
	}
	return left
}

func cutHitParts(s string, parts []*regexp.Regexp) string {
	for _, re := range parts {
		s = re.ReplaceAllString(s, "")
	}
	return s
}

// cutHitCondition takes out the words that give the condition of a failed save, with its duration.
func cutHitCondition(s string, save *ActionSave) string {
	cond, ok := strings.CutPrefix(save.ConditionKey, "condition:")
	if !ok {
		return s
	}
	words := `\b(?:or|and) (?:be |become |be knocked |fall )` + cond
	if save.Duration != "" {
		words += `(?: for ` + regexp.QuoteMeta(save.Duration) + `)?`
	}
	return regexp.MustCompile(words).ReplaceAllString(s, "")
}

func saysSomething(left string) bool { return hitFillerRe.ReplaceAllString(left, "") != "" }
