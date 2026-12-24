package rules

import (
	"regexp"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/srd51"
)

// The counts the SRD writes in words: a pair of claws, the roper's tendrils and the kraken's tentacles.
const gripPair, gripTendrils, gripKraken = 2, 6, 10

// The words of the grapple of a hit (SRD 5.1, Monsters): the target is restrained until the grapple ends, and the
// creature holds only so many at once with the attack.
var (
	gripRestrainsRe = regexp.MustCompile(`(?:target|creature) is restrained|and restrained until the grapple ends`)
	// gripPairsRe counts the claws, pincers or tentacles, each of which holds one.
	gripPairsRe = regexp.MustCompile(`has (two|ten) [a-z]+, each of which can grapple (?:only )?one target`)
	gripTwoRe   = regexp.MustCompile(`doesn't have two other creatures grappled`)
	// gripSameRe is the limit of one tendril: how many the creature has is in its trait (gripTendrilsRe).
	gripSameRe     = regexp.MustCompile(`can't use the same [a-z]+ on another target`)
	gripTendrilsRe = regexp.MustCompile(`can have up to (six) tendrils`)
	gripOneRe      = regexp.MustCompile(`can't [a-z]+(?: its [a-z]+ on)? another target|can't make [a-z]+ attacks against other targets|can [a-z]+ only the grappled creature|isn't already (?:constricting|grappling) a creature`)
	gripCounts     = map[string]int{"two": gripPair, "six": gripTendrils, "ten": gripKraken}
)

// readGrip adds to a grapple what else its text says: whether it restrains and how many the attack holds at once.
func readGrip(h *ActionHitCondition, m *srd51.Monster, desc string) {
	h.Restrained = gripRestrainsRe.MatchString(desc)
	switch {
	case gripPairsRe.MatchString(desc):
		h.MaxHeld = gripCounts[gripPairsRe.FindStringSubmatch(desc)[1]]
	case gripTwoRe.MatchString(desc):
		h.MaxHeld = gripPair
	case gripSameRe.MatchString(desc):
		i := slices.IndexFunc(m.SpecialAbilities, func(a srd51.MonsterAbility) bool { return gripTendrilsRe.MatchString(a.Desc) })
		if i >= 0 {
			h.MaxHeld = gripCounts[gripTendrilsRe.FindStringSubmatch(m.SpecialAbilities[i].Desc)[1]]
		}
	case gripOneRe.MatchString(desc):
		h.MaxHeld = 1
	}
}
