package sight

import (
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
)

// RevealDecision says what a cast does to the hidden creatures it hit: reveal them,
// or ask the master. Neither means they stay hidden. The master's own choice wins;
// without it the table's rule decides, and a rule that asks makes the cast hold the
// turn, whoever casts.
func RevealDecision(rule tablerules.HiddenAreaHitRule, choice *bool) (reveal, ask bool) {
	if choice != nil {
		return *choice, false
	}
	switch rule {
	case tablerules.HiddenAreaHitsKeepHidden:
		return false, false
	case tablerules.HiddenAreaHitsAsk:
		return false, true
	}
	return true, false
}
