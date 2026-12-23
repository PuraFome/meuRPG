// Package maneuver says which rolls a maneuver goes on.
package maneuver

import (
	"slices"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Fits says the maneuver goes on a roll of the kind: a check of the skill and the ability (its targets,
// when it lists any), a save of the ability (its ability, when it names one), the initiative or a weapon attack.
func Fits(m link.Maneuver, applies, skillKey, ability string) bool {
	if m.Applies != applies {
		return false
	}
	switch applies {
	case rules.ManeuverCheck:
		return len(m.Targets) == 0 || slices.ContainsFunc(m.Targets, func(t string) bool {
			return t == "check."+ability || (strings.HasPrefix(skillKey, "skill:") && t == "skill."+strings.TrimPrefix(skillKey, "skill:"))
		})
	case rules.ManeuverSave:
		return m.Ability == "" || m.Ability == ability
	case rules.ManeuverAttack:
		return true // any weapon attack; the attack roll refuses a spell attack and an NPC attacker (play's checkManeuver)
	}
	return true
}
