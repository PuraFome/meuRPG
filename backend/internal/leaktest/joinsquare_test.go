package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A creature the master keeps hidden joins a running fight on a map and takes a square (#1904, RN-10): no player reads
// it or its square.
func TestAHiddenCreatureThatJoinsWithASquareIsReadByNoPlayer(t *testing.T) {
	w := newRollsTable(t)
	name := w.secrets.marker("hid-Novo")
	yes := true
	w.hints.Settle(t)
	watcher := w.watchStream(w.ana)
	before := map[string]bool{}
	for _, c := range w.encounterOf(w.master).GetCombatants() {
		before[c.GetId()] = true
	}
	must(w.master.combat.AddMonsters(t.Context(), rq(&playv1.AddMonstersRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey(), CreatureKey: "monster:goblin", Count: 1,
		Name: name, Hidden: &yes,
	})))
	var id string
	for _, c := range w.encounterOf(w.master).GetCombatants() {
		if !before[c.GetId()] {
			id = c.GetId()
			if !c.GetPlaced() {
				t.Fatalf("the master reads %v, want it on a square: the row checks nothing", c)
			}
		}
	}
	if id == "" {
		t.Fatal("nobody came in")
	}
	read := map[string]string{}
	for who, p := range map[string]*person{"Ana": w.ana, "Caio": w.caio} {
		read[who] = plain(t, w.encounterOf(p)) + plain(t, w.logOf(p))
	}
	read["the table screen"] = plain(t, must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
	must(w.master.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: w.campaign, GameSessionId: w.session})))
	<-watcher.done
	for _, ev := range watcher.events {
		read["Ana's stream"] += plain(t, ev)
	}
	for who, text := range read {
		if strings.Contains(text, id) || strings.Contains(text, name) {
			t.Errorf("%s reads the hidden creature: %s", who, text)
		}
	}
}
