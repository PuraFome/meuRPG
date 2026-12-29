package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The feature window in a combat without a map (RN-25): there is no distance, so a creature beside the owner is the one
// that is near. These tests need the database.

func TestWithoutAMapABesideEnemyStartingItsTurnOpensTheFeatureWindow(t *testing.T) {
	t.Parallel()
	m := haloTable(t)
	e := m.theatreCasters(t, 1)
	m.mustBeside(t, e, "Pensantus", "Goblin")
	e = m.passTo(t, e, "Goblin")
	w := m.windowOf(t, m.ana, kindFeature)
	if w == nil {
		t.Fatalf("Ana reads no FEATURE window when the goblin beside her starts its turn: %v", m.windows(t, m.ana))
	}
	if got := w.GetTrigger(); got.GetActorLabel() != "Goblin" || got.GetFeatureTrigger() != whenItStarts || got.DistanceFt != nil {
		t.Errorf("the window = %v, want the start of the Goblin's turn and no distance", got)
	}
	// Another change of the list, with the two still beside, does not close it.
	m.mustBeside(t, e, "Pensantus", "Goblin", "Capitão Goblin")
	if m.windowOf(t, m.ana, kindFeature) == nil {
		t.Fatal("the window closed while the goblin is still beside Pensantus")
	}
	_, err := m.endTurn(t, m.master, e, true)
	wantBlockedBy(t, "EndTurn while the window waits", err, blockedReactionPending)
	if _, err := m.answerReaction(t, m.ana, e, w.GetId(), useAnswer(0)); err != nil {
		t.Fatalf("Ana's USE of the window: %v", err)
	}
}

func TestWithoutAMapNobodyBesideOpensNoFeatureWindow(t *testing.T) {
	t.Parallel()
	m := haloTable(t)
	e := m.theatreCasters(t, 1)
	m.mustBeside(t, e, "Toren", "Goblin")
	m.passTo(t, e, "Goblin")
	if w := m.windowOf(t, m.master, kindFeature); w != nil {
		t.Errorf("a goblin beside Toren alone opens %v", w)
	}
}

func TestWithoutAMapAHiddenBesideCreaturesFeatureWindowIsTheMastersAlone(t *testing.T) {
	t.Parallel()
	m := haloTable(t)
	e := m.theatreCasters(t, 1)
	hideAgain(t, m.armed, e, "Goblin")
	m.mustBeside(t, e, "Pensantus", "Goblin")
	e = m.passTo(t, e, "Goblin")
	w := m.windowOf(t, m.master, kindFeature)
	if w == nil || w.GetTrigger().GetActorLabel() != "Goblin" || w.GetTrigger().DistanceFt != nil {
		t.Fatalf("the master reads %v, want Pensantus's FEATURE window naming the goblin, with no distance", w)
	}
	for _, u := range []*user{m.ana, m.caio} {
		if got := m.windows(t, u); len(got) != 0 {
			t.Errorf("a player reads %v of the hidden creature's window", got)
		}
		if wait := m.get(t, u).GetReactionWait(); wait.GetTitlePt() != "Esperando o mestre" {
			t.Errorf("a player reads the wait %q, want %q", wait.GetTitlePt(), "Esperando o mestre")
		}
	}
	if lines := logLinesOf(t, m.armed, m.ana, e, playv1.CombatLogKind_COMBAT_LOG_KIND_FEATURE_USED); len(lines) != 0 {
		t.Errorf("Ana reads %v before the answer", lines)
	}
	_, err := m.answerReaction(t, m.ana, e, w.GetId(), passAnswer)
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Errorf("Ana's answer to the hidden creature's window: error = %v, want permission denied", err)
	}
}
