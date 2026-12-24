package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// Who a creature's attack holds (AttackTargets.held_ids) is read by the master alone, a hidden creature's grip too: a
// constrictor snake holds Toren, and no player, the table screen included, reads the snake's lists.
func TestWhoACreatureHoldsIsTheMastersAlone(t *testing.T) {
	w := newWorld(t)
	snake := w.monsterOnTurn("monster:constrictor-snake", w.secrets.marker("snake-name"), true)
	w.applyRider(w.hitToren(snake, "basic:1"))
	options := &playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: snake.GetId()}
	field := []byte("heldIds")

	master := w.master.call(playv1connect.CombatServiceGetTurnOptionsProcedure, options)
	if !master.ok() || !bytes.Contains(master.body, field) {
		t.Fatalf("the master's options of the snake name nobody it holds: the rest proves nothing: %d %s", master.status, shorten(master.body))
	}
	for _, p := range []*person{w.ana, w.caio} {
		if r := p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, options); r.ok() || bytes.Contains(r.body, field) {
			t.Errorf("%s reads the options of the snake: %d %s", p.name, r.status, shorten(r.body))
		}
	}
	screen := must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
	if body := []byte(jsonOf(screen)); bytes.Contains(body, field) {
		t.Errorf("the table screen carries who the snake holds: %s", shorten(body))
	}
}
