package play

import (
	"context"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// combatantsKnown says the actor, the target and the creature a Help is aimed at, when the entry names them, are still in the
// combat. A reaction's line stands without its target, an effect's without its caster.
func (e *logEntry) combatantsKnown(byID map[string]playdb.Combatant) bool {
	in := func(id string) bool {
		_, ok := byID[id]
		return id == "" || ok
	}
	return (in(e.ev.Actor) || e.casterLine()) && (in(e.ev.Target) || e.kind == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION) && in(e.ev.Aimed)
}

// combatantsOfLog are the combatants the log's lines are read with: the combat's, the dismissed creatures too (their lines
// survive a concentration ending), and the players' characters the master took out, so their earlier lines keep the name.
func combatantsOfLog(ctx context.Context, q *playdb.Queries, encounterID string, events []playdb.ListEncounterEventsRow) ([]playdb.Combatant, error) {
	cs, err := q.ListCombatantsWithDismissed(ctx, encounterID)
	for _, e := range events {
		if e.Kind != eventCombatantRemoved {
			continue
		}
		if ev, bad := readEvent(e.Payload); bad == nil && ev.LeftCharacter != "" {
			cs = append(cs, playdb.Combatant{ID: ev.Actor, Kind: kindPlayer, Label: ev.Left, UserID: ev.LeftUser, CharacterID: ev.LeftCharacter})
		}
	}
	return cs, err
}

// combatantLeftLine is the line of a combatant the master took out of the running fight (#1662): everybody's, and the
// master's alone for one he kept hidden. A removal that says no name (a dismissed creature, a combat in setup) is no line.
func combatantLeftLine(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.kind, entry.masterOnly = playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT, entry.ev.NowHidden
	entry.ev.Actor = "" // it is gone: the line reads the name the event keeps
	return entry.ev.Left != ""
}

// fillLeft names who left from the event: its row is gone.
func (e *logEntry) fillLeft(_ *logViewing, out *playv1.CombatLogEntry) bool {
	out.ActorLabel, out.LeftWith = e.ev.Left, e.ev.LeftWith
	return true
}

// correctedLine is the line of a corrected initiative (#1668): the master's alone for an NPC.
func correctedLine(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.kind, entry.masterOnly = playv1.CombatLogKind_COMBAT_LOG_KIND_INITIATIVE_CORRECTED, entry.ev.Secret
	return entry.ev.Corrected != nil
}

// fillInitiative says from what total to what the initiative was corrected.
func (e *logEntry) fillInitiative(_ *logViewing, out *playv1.CombatLogEntry) bool {
	k := e.ev.Corrected
	out.Initiative = &playv1.CombatLogInitiative{From: k.From, To: k.To, Round: k.Round, TakenBack: k.TakenBack, Together: k.Together}
	return true
}

// masterLine is the handler of an event that is a line of the kind for the master alone.
func masterLine(kind playv1.CombatLogKind) logHandler {
	return func(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
		entry.kind, entry.masterOnly = kind, true
		return true
	}
}
