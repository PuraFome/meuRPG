package latejoin

import "testing"

func TestFirstTurnOfOneThatRolledInARunningFight(t *testing.T) {
	t.Parallel()
	// The roll was in round 2; the combatant's group is the third of the order (place 2).
	for name, tc := range map[string]struct {
		ahead  bool
		round  int32
		turn   int
		inTurn bool
		want   int32
	}{
		"its place is still to come":             {true, 2, 0, false, ThisRound},
		"its turn has begun":                     {true, 2, 2, true, NoFirstTurn},
		"its place went by after its turn":       {true, 2, 3, false, NoFirstTurn},
		"a later round, its turn long gone":      {true, 3, 0, false, NoFirstTurn},
		"its place had passed":                   {false, 2, 3, false, NextRound},
		"tied with the group on turn":            {false, 2, 2, false, NextRound},
		"next becomes this when the round turns": {false, 3, 0, false, ThisRound},
		"its turn begins in the next round":      {false, 3, 2, true, NoFirstTurn},
		"it does not come back":                  {false, 4, 0, false, NoFirstTurn},
		"nobody on turn":                         {true, 2, -1, false, ThisRound},
	} {
		m := Mark{Came: Came{Ahead: tc.ahead}, Round: 2}
		if got := m.First(tc.round, 2, tc.turn, tc.inTurn); got != tc.want {
			t.Errorf("%s: First() = %d, want %d", name, got, tc.want)
		}
	}
}

func TestMarksKeepTheNewestRollOfEachCombatant(t *testing.T) {
	t.Parallel()
	got, err := Marks([][]byte{
		[]byte(`{"round":3,"late_roll":{"came":[{"id":"a","ahead":true}]}}`),
		[]byte(`{"round":2,"late_roll":{"came":[{"id":"a"},{"id":"b"}]}}`),
	})
	if err != nil || len(got) != 2 || got["a"].Round != 3 || !got["a"].Ahead || got["b"].Round != 2 || got["b"].Ahead {
		t.Errorf("Marks() = %v, %v", got, err)
	}
}
