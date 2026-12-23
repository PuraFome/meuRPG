// Package coverwire says a cover as the API does and takes it off what an attacker ignores it for.
package coverwire

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

// SpellIgnores is ignoresCover for a spell the caster casts: a ranged spell
// attack, when the caster's spell attacks ignore cover. A saving throw keeps the
// cover's bonus (Chama Sagrada's own rule aside).
func SpellIgnores(t link.Traits, sp link.Spell) bool {
	return sp.AttackType == "ranged" && t.SpellAttackIgnoresCover
}

// ClearPartial takes half and three-quarters cover off a target list's entry: the
// attacker ignores it for this attack. Total cover stays.
func ClearPartial(t *playv1.TargetInReach) {
	if t.GetCover() == playv1.CoverDegree_COVER_DEGREE_HALF || t.GetCover() == playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS {
		t.Cover, t.CoverSource = playv1.CoverDegree_COVER_DEGREE_NONE, playv1.CoverSource_COVER_SOURCE_UNSPECIFIED
	}
}

// DegreeProto is a cover as the API says it: NONE when there is none.
func DegreeProto(key string) playv1.CoverDegree {
	switch key {
	case "half":
		return playv1.CoverDegree_COVER_DEGREE_HALF
	case "three_quarters":
		return playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS
	case "total":
		return playv1.CoverDegree_COVER_DEGREE_TOTAL
	}
	return playv1.CoverDegree_COVER_DEGREE_NONE
}

// SourceProto is a cover's source as the API says it: UNSPECIFIED for none.
func SourceProto(key string) playv1.CoverSource {
	switch key {
	case "map":
		return playv1.CoverSource_COVER_SOURCE_MAP
	case "mark":
		return playv1.CoverSource_COVER_SOURCE_MARK
	}
	return playv1.CoverSource_COVER_SOURCE_UNSPECIFIED
}

// MarkKey is a cover as the table stores the master's mark, and false for
// UNSPECIFIED (not a cover).
func MarkKey(c playv1.CoverDegree) (string, bool) {
	switch c {
	case playv1.CoverDegree_COVER_DEGREE_NONE:
		return "none", true
	case playv1.CoverDegree_COVER_DEGREE_HALF:
		return "half", true
	case playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS:
		return "three_quarters", true
	case playv1.CoverDegree_COVER_DEGREE_TOTAL:
		return "total", true
	}
	return "", false
}

// OrNone is a stored cover, "none" for an unset one.
func OrNone(c string) string {
	if c == "" {
		return "none"
	}
	return c
}
