package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Nobody's senses known is not "nobody sees": facts with no sight.Pair make no creature unseen.
func TestUnseen_NoSensesKnownMakesNobodyUnseen(t *testing.T) {
	t.Parallel()
	npc := playdb.Combatant{ID: "npc", Kind: kindNPC, Side: "foes"}
	hero := playdb.Combatant{ID: "hero", Kind: kindPlayer, Side: "party"}
	f := modeFacts{cs: []playdb.Combatant{npc, hero}}
	for _, pair := range [][2]playdb.Combatant{{npc, hero}, {hero, npc}} {
		s := f.scene(pair[0], pair[1], link.Traits{}, attackShape{}, true, nil)
		if s.AttackerUnseen || s.TargetUnseen {
			t.Errorf("%s on %s: unseen attacker %v, target %v; want neither", pair[0].ID, pair[1].ID, s.AttackerUnseen, s.TargetUnseen)
		}
	}
}
