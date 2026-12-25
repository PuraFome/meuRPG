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

// TakenInTurn counts, by key, the stat block actions that are no attack roll the combatant used in the turn that is on:
// since the latest start of a turn, the undone ones left out. event gives the combat's i-th event of n, newest first.
func TakenInTurn(n int, event func(i int) (id, kind string, payload []byte), actorID string) (map[string]int, error) {
	taken, undone := map[string]int{}, []string{}
	for i := range n {
		id, kind, payload := event(i)
		if kind == eventTurnEnded || kind == eventCombatBegun {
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
}

// ShotsInTurn gives the combatant's attack rolls of the present action: since the latest start of a turn or Action
// Surge of theirs, the undone ones left out. event is as TakenInTurn's.
func ShotsInTurn(n int, event func(i int) (id, kind string, payload []byte), actorID string) ([]combat.Shot, error) {
	var shots []combat.Shot
	var undone []string
	for i := range n {
		id, kind, payload := event(i)
		if kind == eventTurnEnded || kind == eventCombatBegun {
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
		case ev.Actor != actorID || slices.Contains(undone, id):
		case kind == eventAttackRolled:
			shots = append(shots, combat.Shot{Key: ev.Key, Bonus: ev.AsBonus, Reaction: ev.AsReaction, Extra: ev.ExtraUsed, Legendary: ev.SpendCost > 0})
		case ev.Key == actionSurge:
			return shots, nil
		}
	}
	return shots, nil
}
