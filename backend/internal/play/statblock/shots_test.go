package statblock

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The events are newest first: the reading stops at the turn's start and at an Action Surge, and leaves out the undone.
func TestShotsInTurn(t *testing.T) {
	t.Parallel()
	events := []struct{ id, kind, payload string }{
		{"6", eventActionUndone, `{"undone_id":"5"}`},
		{"5", eventAttackRolled, `{"combatant_id":"a","key":"undone"}`},
		{"4", eventAttackRolled, `{"combatant_id":"other","key":"theirs"}`},
		{"3", eventAttackRolled, `{"combatant_id":"a","key":"w","as_bonus":true,"as_reaction":true,"extra_used":true,"spend_cost":1}`},
		{"held", eventAttackRolled, `{"combatant_id":"a","key":"held","reaction":{"hold":true}}`},
		{"2", eventActionTaken, `{"combatant_id":"a","key":"` + actionSurge + `"}`},
		{"1", eventAttackRolled, `{"combatant_id":"a","key":"before"}`},
		{"0", eventTurnEnded, `{}`},
	}
	reads := 0
	read := func() (Rows, error) {
		reads++
		return Rows{N: len(events), At: func(i int) (string, string, []byte) { return events[i].id, events[i].kind, []byte(events[i].payload) }}, nil
	}
	if got, err := ShotsInTurn(read, "a", 0); err != nil || got != nil || reads != 0 {
		t.Errorf("ShotsInTurn with no attack made = %+v, %v after %d reads; want nothing read", got, err, reads)
	}
	got, err := ShotsInTurn(read, "a", 1)
	want := []combat.Shot{{Key: "w", Bonus: true, Reaction: true, Extra: true, Legendary: true}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("ShotsInTurn = %+v, %v; want %+v", got, err, want)
	}
}
