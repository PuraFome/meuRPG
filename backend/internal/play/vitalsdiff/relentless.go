package vitalsdiff

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Relentless says whether the damage that dmg describes (worked out with combat.ApplyDamage on the character's vitals
// now) is the one Relentless Endurance turns into 1 hit point: the character has a use of the resource left, the damage
// carried it from above 0 to 0, and what was left over was less than its hit point maximum (SRD 5.1, "Instant Death":
// that much or more kills outright). A druid in a beast form is not reduced to 0 yet: the beast takes the damage.
func Relentless(now *playv1.CharacterVitals, resource string, dmg combat.DamageResult) bool {
	if !dmg.FellToZero || now.GetWildShape() != nil || dmg.Excess >= int(now.GetHitPointsMax()) {
		return false
	}
	return slices.ContainsFunc(now.GetResources(), func(r *playv1.ResourceUsage) bool {
		return r.GetKey() == resource && r.GetUsed() < r.GetTotal()
	})
}
