package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The seams of #1475: the mark "beyond reach" a player's cast carries for a target when no map says how far it is. The
// fields do not exist on main (SpellTarget.beyond_reach, CastSpellOutsideCombatRequest.beyond_reach_ids); the fix fills
// the body of each seam with the field set and nothing more, and each body starts with t.Helper().

// seamMarkBeyondReach marks a target of a CastSpell request as beyond the spell's reach.
func seamMarkBeyondReach(t *testing.T, target *playv1.SpellTarget) {
	t.Helper()
	t.Fatalf("seam: the request has no mark yet; the fix must set SpellTarget.beyond_reach on the target here")
}

// seamMarkOutsideBeyondReach marks the target (a character id) of a CastSpellOutsideCombat request as beyond the
// spell's reach.
func seamMarkOutsideBeyondReach(t *testing.T, req *playv1.CastSpellOutsideCombatRequest, targetID string) {
	t.Helper()
	t.Fatalf("seam: the request has no mark yet; the fix must add targetID to CastSpellOutsideCombatRequest.beyond_reach_ids here")
}
