package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// #1475, "the mark counts only where the distance is unknown": in a combat with a grid and both squares the measured
// distance decides, so a target marked beyond reach but within the spell's range on the map is accepted. These tests need
// the database (MEURPG_TEST_DATABASE_URL).

// Hold Person (60 ft) at a goblin 20 ft away on the map is accepted though the player marked it beyond reach; at 130 ft it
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
		t.Errorf("Hold Person at 20 ft marked beyond reach on a grid error = %v, want the measured distance to decide", err)
	}
}

// Outside a combat with both tokens on the session's map the measured distance decides, as in a combat: Hold Person (60 ft)
// at Toren 40 ft away is accepted though marked beyond reach; at 100 ft, unmarked, it is refused with the missing feet.
func TestIssue1475_OutsideACombatOnAMapTheMeasuredDistanceDecidesAndTheMarkIsIgnored(t *testing.T) {
	t.Parallel()
	a := outsideParty(t)
	wide := a.h.newMap(a.campaignID, 40)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE game_sessions SET current_map_id = $2 WHERE campaign_id = $1 AND ended_at IS NULL`, a.campaignID, wide); err != nil {
		t.Fatal(err)
	}
	step := 10000 / 40
	at := func(col int) int { return col*step + step/2 }
	a.h.placeToken(wide, a.pens.GetId(), at(0), 5000)
	a.h.placeToken(wide, a.toren.GetId(), at(8), 5000)
	a.mustCastOut(t, a.ana, a.pens, holdPerson, slotOfLevel(2), false, []*charactersv1.Character{a.toren}, a.markToren(t))
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE map_tokens SET x_bp = $3 WHERE map_id = $1 AND character_id = $2`, wide, a.toren.GetId(), at(20)); err != nil {
		t.Fatal(err)
	}
	_, err := a.castOut(t, a.ana, a.pens, holdPerson, slotOfLevel(2), false, []*charactersv1.Character{a.toren})
	b := wantCastingBlocked(t, "Hold Person at 100 ft, unmarked", err, playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_TARGET_OUT_OF_REACH)
	if b.GetMissingFt() != 40 {
		t.Errorf("missing = %d ft, want 40", b.GetMissingFt())
	}
}
