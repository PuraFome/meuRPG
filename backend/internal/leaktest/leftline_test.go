package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// takeOutLeft takes the line that says a combatant left the fight (#1662, RN-22) out of a person's log. The log holds exactly
// one, of that name, that names nothing else of who left; a round it leaves with no line goes with it.
func takeOutLeft(t *testing.T, who string, log *playv1.ListCombatLogResponse, name string) *playv1.ListCombatLogResponse {
	t.Helper()
	var names []string
	for _, r := range log.GetRounds() {
		r.Entries = slices.DeleteFunc(r.Entries, func(e *playv1.CombatLogEntry) bool {
			if e.GetKind() != playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT {
				return false
			}
			alone := &playv1.CombatLogEntry{Id: e.GetId(), Kind: e.GetKind(), At: e.GetAt(), Round: e.GetRound(), ActorLabel: e.GetActorLabel()}
			if !proto.Equal(e, alone) {
				t.Errorf("%s: the line of who left says more than the name: %v", who, e)
			}
			names = append(names, e.GetActorLabel())
			return true
		})
	}
	if !slices.Equal(names, []string{name}) {
		t.Errorf("%s reads the lines of who left %q, want one of %q", who, names, name)
	}
	log.Rounds = slices.DeleteFunc(log.Rounds, func(r *playv1.CombatLogRound) bool { return len(r.GetEntries()) == 0 })
	return log
}

// labelOfFighter is the label the master reads for a combatant, taken before it leaves.
func (rt *rollsTable) labelOfFighter(t *testing.T, id string) string {
	t.Helper()
	for _, c := range rt.encounterOf(rt.master).GetCombatants() {
		if c.GetId() == id {
			return c.GetLabel()
		}
	}
	t.Fatalf("no combatant %s in the fight", id)
	return ""
}
