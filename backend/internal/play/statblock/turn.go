package statblock

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The kinds of the combat's events TakenInTurn and ShotsInTurn read (play names them the same).
const (
	eventCombatBegun  = "combat_begun"
	eventTurnEnded    = "turn_ended"
	eventActionUndone = "action_undone"
	eventSpellCast    = "spell_cast"
	eventActionTaken  = "action_taken"
	eventAttackRolled = "attack_rolled"
)

// actionSurge is the action that gives the turn another action.
const actionSurge = "feature:action-surge-1-use"

// takenEvent is what TakenInTurn reads of an event.
type takenEvent struct {
	Actor      string          `json:"combatant_id"`
	Key        string          `json:"key"`
	Act        json.RawMessage `json:"creature_action"`
	Undone     string          `json:"undone_id"`
	UndoneAlso []string        `json:"undone_also"`
}

// Rows are the combat's events, newest first: At gives the i-th of N.
type Rows struct {
	N  int
	At func(i int) (id, kind string, payload []byte)
}

// Events reads them. One that reads once (sync.OnceValues) serves every reading of a turn.
type Events func() (Rows, error)

func (e Events) read() (Rows, error) {
	rows, err := e()
	if err != nil {
		return rows, fmt.Errorf("read what the turn did: %w", err)
	}
	return rows, nil
}

// TakenInTurn counts, by key, the stat block actions that are no attack roll the combatant used in the turn that is on:
// since the latest start of a turn, the undone ones left out.
func TakenInTurn(events Events, actorID string) (map[string]int, error) {
	rows, err := events.read()
	if err != nil {
		return nil, err
	}
	taken, undone := map[string]int{}, []string{}
	for i := range rows.N {
		id, kind, payload := rows.At(i)
		if kind == eventTurnEnded && !slices.Contains(undone, id) || kind == eventCombatBegun {
			break
		}
		if kind != eventActionUndone && kind != eventSpellCast {
			continue
		}
		var ev takenEvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return nil, fmt.Errorf("read an event payload: %w", err)
		}
		switch {
		case kind == eventActionUndone:
			undone = append(append(undone, ev.Undone), ev.UndoneAlso...)
		case ev.Act != nil && ev.Actor == actorID && !slices.Contains(undone, id):
			taken[ev.Key]++
		}
	}
	return taken, nil
}

// shotEvent is what ShotsInTurn reads of an event.
type shotEvent struct {
	takenEvent
	AsBonus    bool  `json:"as_bonus"`
	AsReaction bool  `json:"as_reaction"`
	ExtraUsed  bool  `json:"extra_used"`
	SpendCost  int32 `json:"spend_cost"`
	Reaction   struct {
		Hold bool `json:"hold"`
	} `json:"reaction"`
}

// stands says the event is a roll or an action of the combatant that happened: not undone, and not one a reaction holds.
func (ev shotEvent) stands(actorID, id string, undone []string) bool {
	return ev.Actor == actorID && !ev.Reaction.Hold && !slices.Contains(undone, id)
}

// ShotsInTurn gives the combatant's attack rolls of the present action: since the latest start of a turn or Action
// Surge of theirs, the undone ones left out. A held action is no roll: nothing of it happened yet. attacksMade is the
// combatant's count of attacks: an attack of the action raises it (a cantrip of one beam uses the whole action and raises
// nothing) and Action Surge clears it, so at 0 there is no shot of the present action and the events are not read.
func ShotsInTurn(events Events, actorID string, attacksMade int32) ([]combat.Shot, error) {
	if attacksMade == 0 {
		return nil, nil
	}
	rows, err := events.read()
	if err != nil {
		return nil, err
	}
	var shots []combat.Shot
	var undone []string
	for i := range rows.N {
		id, kind, payload := rows.At(i)
		if kind == eventTurnEnded && !slices.Contains(undone, id) || kind == eventCombatBegun {
			break
		}
		if kind != eventActionUndone && kind != eventActionTaken && kind != eventAttackRolled {
			continue
		}
		var ev shotEvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			return nil, fmt.Errorf("read an event payload: %w", err)
		}
		switch {
		case kind == eventActionUndone:
			undone = append(append(undone, ev.Undone), ev.UndoneAlso...)
		case !ev.stands(actorID, id, undone):
		case kind == eventAttackRolled:
			shots = append(shots, combat.Shot{Key: ev.Key, Bonus: ev.AsBonus, Reaction: ev.AsReaction, Extra: ev.ExtraUsed, Legendary: ev.SpendCost > 0})
		case ev.Key == actionSurge:
			return shots, nil
		}
	}
	return shots, nil
}
