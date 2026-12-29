package play

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The master's "Desfazer" of a turn's end. What the end and the next start wrote in the combatants, in their states and in the
// encounter comes back. A write anywhere else (combatTx.turnFixed, the vitals in told) leaves the event without its mark.

// turnEnding is the turn as EndTurn found it, with the number of the session's latest event then.
type turnEnding struct {
	cs      []playdb.Combatant
	round   int32
	current string
	since   int32
}

// turnBack is the mark that an end of turn can be taken back, and what it goes back to.
type turnBack struct {
	Round   int32              `json:"round"`
	Current string             `json:"current"`
	Since   int32              `json:"since"`
	Snaps   map[string]turnWas `json:"snaps,omitempty"`
}

// turnWas is what the undo of a turn's end writes back on one combatant.
type turnWas struct {
	turnSnap
	Conditions []string `json:"conditions"`
	Own        []string `json:"own_conditions"`
}

func turnWasOf(c playdb.Combatant) turnWas {
	return turnWas{turnSnap: *turnSnapOf(c), Conditions: c.Conditions, Own: c.OwnConditions}
}

// noteTurnEnding keeps the turn that is about to end.
func noteTurnEnding(ctx context.Context, c *combatTx, cs []playdb.Combatant) error {
	latest, err := c.q.ListRecentSessionEvents(ctx, playdb.ListRecentSessionEventsParams{GameSessionID: c.session.ID, Limit: 1})
	if err != nil {
		return fmt.Errorf("read the latest event: %w", err)
	}
	c.ending = &turnEnding{cs: slices.Clone(cs), round: c.enc.Round, current: conv.OrZero(c.enc.CurrentCombatantID)}
	if len(latest) > 0 {
		c.ending.since = latest[0].Seq
	}
	return nil
}

// keepTurn puts the mark in the event of an end of turn that wrote nothing the undo cannot give back.
func (c *combatTx) keepTurn(ctx context.Context, payload any) (any, error) {
	ev, ok := payload.(actionEvent)
	if !ok || c.ending == nil {
		return payload, nil
	}
	if c.turnFixed || len(c.told) > 0 {
		c.endedEffects = nil // no undo reads the rows, and nothing drops them from an event over the budget
		return payload, nil
	}
	now, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	ev.Turn = &turnBack{Round: c.ending.round, Current: c.ending.current, Since: c.ending.since, Snaps: map[string]turnWas{}}
	for _, was := range c.ending.cs {
		if is, here := combatantByID(now, was.ID); here && !reflect.DeepEqual(turnWasOf(was), turnWasOf(is)) {
			ev.Turn.Snaps[was.ID] = turnWasOf(was)
		}
	}
	return ev, nil
}

// linesSince are the events the end wrote before its own: they go back with it. A dropped damage keeps its line and its own undo.
func (t *turnBack) linesSince(recent []playdb.ListRecentSessionEventsRow, last playdb.ListRecentSessionEventsRow) []string {
	var ids []string
	for _, e := range recent {
		if e.Seq > t.Since && e.Seq < last.Seq && e.Kind != eventDamageDiscarded {
			ids = append(ids, e.ID)
		}
	}
	return ids
}

// turnBack puts back the turns of the combatants, their conditions, the round and who is on turn.
func (u *undoer) turnBack(ctx context.Context, ev actionEvent) error {
	t := ev.Turn
	if t == nil {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO, "this end of turn cannot be undone")
	}
	for id, was := range t.Snaps {
		if _, here := u.find(id); !here {
			continue
		}
		if err := u.c.q.RestoreCombatantTurn(ctx, was.restore(id)); err != nil {
			return fmt.Errorf("put back the turn: %w", err)
		}
		if err := u.c.q.SetCombatantConditions(ctx, playdb.SetCombatantConditionsParams{ID: id, Conditions: nonNil(was.Conditions), OwnConditions: nonNil(was.Own)}); err != nil {
			return fmt.Errorf("put back the conditions: %w", err)
		}
	}
	// The areas' marks of a part of a shared turn are renamed back with it.
	return setCurrent(ctx, u.c, t.Current, t.Round, u.c.enc.CurrentCombatantID)
}
