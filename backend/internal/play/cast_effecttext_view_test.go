package play

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Who reads the line of what a spell did to a target (RN-20): the master, the caster's player and the target's
// player. It needs no database.
func TestEffectTextIsReadByTheMasterTheCasterAndTheTarget(t *testing.T) {
	t.Parallel()
	content, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("LoadSRD() error = %v", err)
	}
	casterUser, targetUser := "ana", "caio"
	caster := playdb.Combatant{ID: "caster", Kind: kindPlayer, UserID: &casterUser}
	target := playdb.Combatant{ID: "target", Label: "Toren", Kind: kindPlayer, UserID: &targetUser}
	ev := actionEvent{Key: "spell:barkskin", Slot: &slotRef{Level: 2}}
	const line = "CA mínima 16 por até 1 hora."
	applied := castHit{Target: "target", Lasting: lastingApplied}
	for name, tc := range map[string]struct {
		v    combatViewer
		h    castHit
		want string
	}{
		"the master":              {combatViewer{master: true}, applied, line},
		"the caster's player":     {combatViewer{userID: "ana"}, applied, line},
		"the target's player":     {combatViewer{userID: "caio"}, applied, line},
		"a third player":          {combatViewer{userID: "bia"}, applied, ""},
		"a target with no effect": {combatViewer{master: true}, castHit{Target: "target", Lasting: lastingNoEffect}, ""},
		"a hit nothing applied":   {combatViewer{master: true}, castHit{Target: "target"}, ""},
	} {
		if got := targetResultProto(content, ev, tc.h, tc.v, caster, target).GetEffectTextPt(); got != tc.want {
			t.Errorf("%s reads %q, want %q", name, got, tc.want)
		}
	}
}
