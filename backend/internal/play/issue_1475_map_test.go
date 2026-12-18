package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// #1475, "the mark counts only where the distance is unknown": in a combat with a grid and both squares the measured
// distance decides, so a target marked beyond reach but within the spell's range on the map is accepted. These tests need
// the database (MEURPG_TEST_DATABASE_URL).

// Hold Person (60 ft) at a goblin 16 ft away on the map is accepted though the player marked it beyond reach; at 120 ft it
// is still refused with the measured distance, mark or not.
func TestIssue1475_OnAGridTheMeasuredDistanceDecidesAndTheMarkIsIgnored(t *testing.T) {
	t.Parallel()
	a := newResourceTableWith(t, []string{rules.MetamagicDistant})
	wide := a.h.newMap(a.campaignID, 40)
	if _, err := a.master.play.SetCurrentMap(t.Context(), connect.NewRequest(&playv1.SetCurrentMapRequest{CampaignId: a.campaignID, MapId: wide})); err != nil {
		t.Fatalf("SetCurrentMap() error = %v", err)
	}
	e := a.sorcererFight(t, map[string][2]int32{"Nael": {1, 1}, "Tavo": {5, 3}, "Orla": {6, 3}, "Goblin": {5, 1}, "Capitão Goblin": {27, 1}})
	far := a.at(t, "Capitão Goblin")
	seamMarkBeyondReach(t, far[0])
	_, err := a.castWith(t, a.ana, e, "Nael", holdPerson, slotOfLevel(2), far)
	b := wantBlockedBy(t, "Hold Person at 130 ft", err, blockedOutOfReach)
	if b.GetMissingFt() == 0 {
		t.Errorf("the refusal at 130 ft has no missing_ft, want the measured distance's")
	}
	near := a.at(t, "Goblin")
	seamMarkBeyondReach(t, near[0])
	if _, err := a.castWith(t, a.ana, e, "Nael", holdPerson, slotOfLevel(2), near); err != nil {
		t.Errorf("Hold Person at 16 ft marked beyond reach on a grid error = %v, want the measured distance to decide", err)
	}
}
