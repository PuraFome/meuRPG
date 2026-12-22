package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Only the master's end of a turn drops the question of the one whose turn ends: its player, and another player who may end the part
// (the rider of a controlled mount), are held until it is answered.
func TestOnlyTheMasterEndsTheTurnOverAQuestion(t *testing.T) {
	t.Parallel()
	pc := playdb.Combatant{UserID: new("caio")}
	cases := []struct {
		name string
		v    combatViewer
		c    playdb.Combatant
		want bool
	}{
		{"the master over a character", combatViewer{master: true, userID: "samuel"}, pc, true},
		{"the master over an NPC", combatViewer{master: true, userID: "samuel"}, playdb.Combatant{}, true},
		{"the owner", combatViewer{userID: "caio"}, pc, false},
		{"another player", combatViewer{userID: "ana"}, pc, false},
		{"a rider over a mount of nobody", combatViewer{userID: "ana"}, playdb.Combatant{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.v.runsFor(tc.c); got != tc.want {
				t.Errorf("runsFor() = %v, want %v", got, tc.want)
			}
		})
	}
}
