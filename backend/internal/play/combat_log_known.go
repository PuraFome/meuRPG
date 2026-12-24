package play

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// combatantsKnown says the actor, the target and the creature a Help is aimed at, when the entry names them, are still in the
// combat. A reaction's line stands without its target.
func (e *logEntry) combatantsKnown(byID map[string]playdb.Combatant) bool {
	in := func(id string) bool {
		_, ok := byID[id]
		return id == "" || ok
	}
	return in(e.ev.Actor) && (in(e.ev.Target) || e.kind == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION) && in(e.ev.Aimed)
}
