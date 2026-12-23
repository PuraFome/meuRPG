package damagesteps

// savageAttacksNamePT is the trait's name as the damage line writes it.
const savageAttacksNamePT = "Ataques Selvagens"

// brutalCriticalNamePT is the feature's name as the damage line writes it.
const brutalCriticalNamePT = "Crítico Brutal"

// ExtraDiceName is the Portuguese name of the feature that adds the extra dice,
// empty when there are none. savage is how many of the extra dice are the
// Savage Attacks'; the rest are Brutal Critical's.
func ExtraDiceName(extra, savage int32) string {
	switch {
	case extra < 1:
		return ""
	case savage < 1:
		return brutalCriticalNamePT
	case savage >= extra:
		return savageAttacksNamePT
	}
	return brutalCriticalNamePT + " e " + savageAttacksNamePT
}
