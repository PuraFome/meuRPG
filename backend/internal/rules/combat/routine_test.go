package combat

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestStepsAllowed(t *testing.T) {
	t.Parallel()
	plan := &rules.MonsterPlan{Actions: []rules.ActionPlan{{Routines: [][]rules.MultiattackStep{
		{{ActionKey: "m#presence"}, {ActionKey: "m#bite", Count: 1}},
		{{ActionKey: "m#bite", Count: 2}, {Name: "Spellcasting"}},
	}}}}
	for key, want := range map[string]int{"m#presence": 1, "m#bite": 2, "m#tail": 0, "": 0} {
		if got := StepsAllowed(plan, key); got != want {
			t.Errorf("StepsAllowed(%q) = %d, want %d", key, got, want)
		}
	}
}

func TestAttacksLeftAfterAStepOfTheRoutine(t *testing.T) {
	t.Parallel()
	step := TurnState{ActionUsed: true, LastAttackKey: RoutineAttackKey}
	if got := AttacksLeft(3, step); got != 3 || !RoutineOpen(step) {
		t.Errorf("after a step: %d attacks left, routine open %v, want 3 and true", got, RoutineOpen(step))
	}
	if RoutineOpen(TurnState{ActionUsed: true}) {
		t.Error("a routine is open with the action spent on something else")
	}
}
