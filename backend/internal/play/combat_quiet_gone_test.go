package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A window that holds nothing closes when its caster left the combat, or every creature it is about did.
func TestAQuietWindowIsGoneWithItsCaster(t *testing.T) {
	t.Parallel()
	quiet := windowTrigger{Actor: "caster", Held: []string{"creature"}, Quiet: true}
	held := windowTrigger{Actor: "caster", Held: []string{"creature"}}
	for _, tc := range []struct {
		name string
		t    windowTrigger
		here []string
		want bool
	}{
		{"both here", quiet, []string{"caster", "creature"}, false},
		{"the caster left", quiet, []string{"creature"}, true},
		{"the creature left", quiet, []string{"caster"}, true},
		{"a window that holds the cast follows its creatures", held, []string{"creature"}, false},
	} {
		byID := map[string]playdb.Combatant{}
		for _, id := range tc.here {
			byID[id] = playdb.Combatant{ID: id}
		}
		if got := resistGone(tc.t, byID); got != tc.want {
			t.Errorf("%s: gone = %v, want %v", tc.name, got, tc.want)
		}
	}
}
