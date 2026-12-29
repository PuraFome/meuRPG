package play

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// combatantsKnown says the actor, the target and the creature a Help is aimed at, when the entry names them, are still in the
// combat. A reaction's line stands without its target, an effect's without its caster.
func (e *logEntry) combatantsKnown(byID map[string]playdb.Combatant) bool {
	if e.kind == playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT {
		return true // it names who is gone, from the event
	}
	in := func(id string) bool {
		_, ok := byID[id]
		return id == "" || ok
	}
	return (in(e.ev.Actor) || e.casterLine()) && (in(e.ev.Target) || e.kind == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION) && in(e.ev.Aimed)
}
