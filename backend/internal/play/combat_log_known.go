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
// survive a concentration ending), and those the master took out, so their earlier lines keep the name.
func combatantsOfLog(ctx context.Context, q *playdb.Queries, encounterID string, events []playdb.ListEncounterEventsRow) ([]playdb.Combatant, error) {
	cs, err := q.ListCombatantsWithDismissed(ctx, encounterID)
	for _, e := range events {
		cs = withLeft(cs, e.Kind, e.Payload)
	}
	return cs, err
}

// leaver is what a removal keeps of each combatant whose row goes: what its lines and numbers are read with.
type leaver struct {
	ID, Label, Kind, CharacterID                 string
	UserID, CreatureID, MonsterKey, SummonAttack *string
	Hidden, ActsOnOwnerBonus                     bool
}

// withLeft adds to cs who the event took out of the running fight (none for any other event).
func withLeft(cs []playdb.Combatant, kind string, payload []byte) []playdb.Combatant {
	if kind != eventCombatantRemoved {
		return cs
	}
	ev, _ := readEvent(payload)                   // one that cannot be read is empty: nobody left
	if ev.Gone == nil && ev.LeftCharacter != "" { // written before the list: a player's character alone
		ev.Gone = []leaver{{ID: ev.Actor, Label: ev.Left, Kind: kindPlayer, UserID: ev.LeftUser, CharacterID: ev.LeftCharacter}}
	}
	for _, l := range ev.Gone {
		cs = append(cs, playdb.Combatant{ID: l.ID, Label: l.Label, Kind: l.Kind, CharacterID: l.CharacterID, UserID: l.UserID, Hidden: l.Hidden, CreatureID: l.CreatureID, MonsterKey: l.MonsterKey, SummonAttack: l.SummonAttack, ActsOnOwnerBonus: l.ActsOnOwnerBonus})
	}
	return cs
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
