package play

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// combatantLeftLine is the line of a combatant the master took out of the running fight (#1662): everybody's, and the
// master's alone for one he kept hidden. A removal that says no name (a dismissed creature, a combat in setup) is no line.
func combatantLeftLine(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.kind, entry.masterOnly = playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT, entry.ev.NowHidden
	return entry.ev.Left != ""
}

// fillLeft names who left from the event: its row is gone.
func (e *logEntry) fillLeft(_ *logViewing, out *playv1.CombatLogEntry) bool {
	out.ActorLabel = e.ev.Left
	return true
}

// masterLine is the handler of an event that is a line of the kind for the master alone.
func masterLine(kind playv1.CombatLogKind) logHandler {
	return func(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
		entry.kind, entry.masterOnly = kind, true
		return true
	}
}

// combatLogChangedMessage is the hint that the combat's log changed.
func combatLogChangedMessage(encounterID string, full bool) *playv1.WatchGameSessionResponse {
	return &playv1.WatchGameSessionResponse{Event: &playv1.WatchGameSessionResponse_CombatLogChanged_{
		CombatLogChanged: &playv1.WatchGameSessionResponse_CombatLogChanged{EncounterId: encounterID, Full: full},
	}}
}
