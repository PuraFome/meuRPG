package characters

import (
	"encoding/json"
	"strings"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The fields of a hit_rider reach the rules from the stored TableEffect.
func TestTheFieldsOfAHitRiderReachTheRules(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(tableEffectsOf([]*rulesv1.TableEffect{{Type: "hit_rider", ForcedMove: "pull", ForcedMoveFt: 15, SaveAbility: "str", Ability: "int"}}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"forced_move":"pull"`, `"forced_move_ft":15`, `"save_ability":"str"`, `"ability":"int"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("effect = %s, want %s", raw, want)
		}
	}
}
