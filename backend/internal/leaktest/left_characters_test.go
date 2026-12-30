package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// tableScreen is what the table screen reads now.
func (w *lateJoinWorld) tableScreen(t *testing.T) string {
	t.Helper()
	return plain(t, must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
}

// Who left is the master's and that player's alone (#1662, RN-10): another player and the table screen learn nothing of
// Encounter.left_characters.
func TestLeftCharactersTellNoOtherPlayer(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, false)
	w.remove(t, w.comeIn(t))
	for who, c := range map[string]struct {
		p    *person
		want int
	}{"the master": {w.master, 1}, "its player": {w.duda, 1}, "another player": {w.ana, 0}} {
		if got := w.encounterOf(c.p).GetLeftCharacters(); len(got) != c.want {
			t.Errorf("%s reads left_characters %v, want %d", who, got, c.want)
		}
	}
	if screen := w.tableScreen(t); strings.Contains(screen, w.brisa) {
		t.Errorf("the table screen reads the character that left: %s", screen)
	}
}

// A hidden creature the master removes is in no answer, and is no leaver for anybody (RN-10).
func TestAHiddenCreatureTheMasterRemovesIsInNoAnswer(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, true)
	var hidden, name string
	for _, c := range w.encounterOf(w.master).GetCombatants() {
		if c.GetHidden() {
			hidden, name = c.GetId(), c.GetLabel()
		}
	}
	w.remove(t, hidden)
	for who, read := range map[string]string{"Ana": w.readAll(t, w.ana), "Duda": w.readAll(t, w.duda), "the table screen": w.tableScreen(t)} {
		if strings.Contains(read, hidden) || strings.Contains(read, name) {
			t.Errorf("%s reads the hidden creature that left: %s", who, read)
		}
	}
	if got := w.encounterOf(w.master).GetLeftCharacters(); len(got) != 0 {
		t.Errorf("the master reads left_characters %v, want none", got)
	}
}
