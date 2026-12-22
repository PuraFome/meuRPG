package advantage

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

func TestAutoFail(t *testing.T) {
	t.Parallel()
	names := map[string]string{"condition:paralyzed": "Paralisado", "condition:stunned": "Atordoado", "condition:unconscious": "Inconsciente"}
	hiding := func(keys ...string) func(combat.Source) bool {
		return func(src combat.Source) bool { return slices.Contains(keys, src.Condition) }
	}
	for name, tc := range map[string]struct {
		conditions []string
		ability    string
		down       bool
		hidden     []string
		master     string
		player     string
	}{
		"no condition":                 {ability: "dex"},
		"a save that rolls":            {conditions: []string{"condition:paralyzed"}, ability: "wis"},
		"one condition":                {conditions: []string{"condition:stunned"}, ability: "str", master: "Atordoado", player: "Atordoado"},
		"0 hit points wins":            {conditions: []string{"condition:paralyzed", "condition:unconscious"}, ability: "dex", down: true, master: "A 0 pontos de vida", player: "A 0 pontos de vida"},
		"the first of two":             {conditions: []string{"condition:stunned", "condition:paralyzed"}, ability: "dex", master: "Paralisado", player: "Paralisado"},
		"a hidden one":                 {conditions: []string{"condition:paralyzed"}, ability: "dex", hidden: []string{"condition:paralyzed"}, master: "Paralisado", player: "Outra fonte"},
		"the one the player may read":  {conditions: []string{"condition:paralyzed", "condition:stunned"}, ability: "dex", hidden: []string{"condition:paralyzed"}, master: "Atordoado", player: "Atordoado"},
		"the first of two hidden ones": {conditions: []string{"condition:stunned", "condition:paralyzed"}, ability: "dex", hidden: []string{"condition:paralyzed", "condition:stunned"}, master: "Paralisado", player: "Outra fonte"},
	} {
		got := AutoFail(combat.Creature{Conditions: tc.conditions}, tc.ability, false, tc.down, names, hiding(tc.hidden...))
		if got.Failed() != (tc.master != "") || got.For(true) != tc.master || got.For(false) != tc.player {
			t.Errorf("%s: AutoFail = %+v, want %q for the master and %q for a player", name, got, tc.master, tc.player)
		}
		if got.Unless(true).Failed() || got.Unless(false) != got || AutoFail(combat.Creature{Conditions: tc.conditions}, tc.ability, true, tc.down, names, nil).Failed() {
			t.Errorf("%s: a drawn die and an ability check draw a die", name)
		}
	}
}
