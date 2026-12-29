package characters

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The row of a feature that waits for a trigger says which kinds it waits for (ActionOption.trigger_kinds).
func TestAFeatureRowSaysTheKindsOfItsTrigger(t *testing.T) {
	t.Parallel()
	o := actionOptionToProto(combat.ActionOption{Action: rules.Action{Use: &rules.ActionUse{
		Trigger: &rules.FeatureTrigger{Kinds: []string{rules.FeatureTriggerStartsTurn, rules.FeatureTriggerMoves}, RangeFt: 10},
	}}})
	// By name, so the test compiles without the field.
	field := o.ProtoReflect().Descriptor().Fields().ByName("trigger_kinds")
	if field == nil {
		t.Fatal("ActionOption has no trigger_kinds field")
	}
	got := o.ProtoReflect().Get(field).List()
	if got.Len() != 2 || got.Get(0).Enum() != 1 || got.Get(1).Enum() != 2 {
		t.Errorf("trigger_kinds = %v, want the start of a turn and the move", got)
	}
}
