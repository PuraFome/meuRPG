package characters

import (
	"testing"

	"google.golang.org/protobuf/proto"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The jump limits of a turn come from the numbers on the combatant, for a character and a creature alike; with no
// ability scores there are none.
func TestTurnJumps(t *testing.T) {
	t.Parallel()
	turn := link.Turn{JumpLongDFt: 120, JumpHighDFt: 40, LastMoveDFt: 100}
	strong := rules.Derived{Abilities: []rules.AbilityScore{{Ability: rules.STR, Score: 12, Modifier: 1}}}
	want := &rulesv1.JumpLimits{LongRunningDft: 120, LongStandingDft: 60, HighRunningDft: 40, HighStandingDft: 20, RunningStart: true}
	if got := turnJumps(strong, turn); !proto.Equal(got, want) {
		t.Errorf("turnJumps = %v, want %v", got, want)
	}
	if got := turnJumps(rules.Derived{}, turn); got != nil {
		t.Errorf("turnJumps of a sheet with no ability scores = %v, want none", got)
	}
}
