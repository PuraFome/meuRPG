package reach

import playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"

// CoverDegree is a cover's key as the API says it: NONE when there is none.
func CoverDegree(key string) playv1.CoverDegree {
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

// CoverSource is the key of a cover's source as the API says it: UNSPECIFIED for none.
func CoverSource(key string) playv1.CoverSource {
	switch key {
	case "map":
		return playv1.CoverSource_COVER_SOURCE_MAP
	case "mark":
		return playv1.CoverSource_COVER_SOURCE_MARK
	}
	return playv1.CoverSource_COVER_SOURCE_UNSPECIFIED
}

// CoverKey is a cover as the table stores the master's mark, and false for
// UNSPECIFIED (not a cover).
func CoverKey(c playv1.CoverDegree) (string, bool) {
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
