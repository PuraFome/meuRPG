package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// What a window's answer did stays when its reactor leaves the combat: the answered window is kept with no reactor, and the
// Protection it used still gives the replayed attack disadvantage.
func TestAProtectionOfABearerWhoLeftStaysOnTheReplay(t *testing.T) {
	t.Parallel()
	st := replayStateOf(playdb.ReactionHold{Data: []byte("{}")}, []playdb.ReactionWindow{{
		Kind: string(reaction.ProtectionKind), Status: windowAnswered, Outcome: []byte(`{"used":true}`),
	}})
	f := &attackFlow{c: &combatTx{replay: st}, v: combatViewer{master: true}, req: &playv1.RollAttackRequest{}, call: attackCall{in: rollInput{inApp: true}}}
	if err := f.applyProtection(); err != nil {
		t.Fatalf("applyProtection() error = %v", err)
	}
	if f.truth.Mode != combat.ModeDisadvantage {
		t.Errorf("the replayed attack's mode = %v, want disadvantage", f.truth.Mode)
	}
	if got := f.protectedBy(); len(got) != 0 {
		t.Errorf("the attack's protectors = %q, want none to give a reaction back to", got)
	}
}
