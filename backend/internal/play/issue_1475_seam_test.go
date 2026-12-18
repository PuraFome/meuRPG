package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The seams of #1475: the mark "beyond reach" a player's cast carries for a target when no map says how far it is
// (SpellTarget.beyond_reach, CastSpellOutsideCombatRequest.beyond_reach_ids).

// seamMarkBeyondReach marks a target of a CastSpell request as beyond the spell's reach.
func seamMarkBeyondReach(t *testing.T, target *playv1.SpellTarget) {
	t.Helper()
	target.BeyondReach = true
}

// seamMarkOutsideBeyondReach marks the target (a character id) of a CastSpellOutsideCombat request as beyond the
// spell's reach.
func seamMarkOutsideBeyondReach(t *testing.T, req *playv1.CastSpellOutsideCombatRequest, targetID string) {
	t.Helper()
	req.BeyondReachIds = append(req.BeyondReachIds, targetID)
}
