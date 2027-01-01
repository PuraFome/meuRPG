package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A point of an area past the edge of the map comes into being on the near side (SRD 5.1, "Targets": the edge is an
// obstruction, like a wall). On a map with the fog of war, a player is told of such a point as of any square they have
// not seen. These tests need the database. The two worlds are the cave on a map of 24 x 16 squares and on one of
// 30 x 20: the walls of the cave hide what the larger one has more, so the players see the same part of both. West of
// (0,7) and (0,8) both maps end.

// onMapOfSize is the cave with the fog on, on the larger map when larger is set.
func onMapOfSize(t *testing.T, c *cave, larger bool) *fogCave {
	t.Helper()
	if larger {
		c.execSQL(t, `UPDATE gallery_images SET width = 1500, height = 1000 WHERE id = (SELECT image_id FROM maps WHERE id = $1)`, c.mapID)
		c.execSQL(t, `UPDATE maps SET grid_columns = 30 WHERE id = $1`, c.mapID)
	}
	return newFogCaveWith(t, c)
}

// edgeFight is the fight with Pensantus on turn at the west end of the cave, far from the room to the east.
func edgeFight(t *testing.T, larger bool) *fogCave {
	t.Helper()
	f := onMapOfSize(t, edgeCave(t), larger)
	f.startAtWestEnd(t)
	return f
}

// edgeCave is the cave with Pensantus, a wizard with the spells placed at a point.
func edgeCave(t *testing.T) *cave {
	t.Helper()
	return newCaveWith(t, 9, []string{fireball, sleepSpell, wallOfFireKey, flamingSphereKey})
}

// startAtWestEnd starts the fight of edgeFight and passes the turn to Pensantus.
func (c *cave) startAtWestEnd(t *testing.T) {
	t.Helper()
	e := c.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId(), Count: 3}},
		npcRolls: []int{2, 2, 2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		reveal:   []string{"Goblin 1", "Goblin 2", "Goblin 3"},
		at: map[string][2]int32{
			"Pensantus": {4, 7}, "Toren": {5, 7}, "Brisa": {3, 7},
			"Goblin 1": {15, 7}, "Goblin 2": {22, 8}, "Goblin 3": {20, 3},
		},
	})
	c.passTo(t, e, "Pensantus")
}

// pointPreview previews Pensantus's spell at the point as u, laying the wall to the east for the Wall of Fire.
func (f *fogCave) pointPreview(t *testing.T, u *user, spell string, slot, col, row int32) (*playv1.PreviewSpellAreaResponse, error) {
	t.Helper()
	req := &playv1.PreviewSpellAreaRequest{
		CampaignId: f.campaignID, EncounterId: f.get(t, f.master).GetId(), CasterId: f.id(t, "Pensantus"), SpellKey: spell,
		Slot: slotOfLevel(slot), Area: &playv1.PreviewSpellAreaRequest_Origin{Origin: at(col, row)},
	}
	if spell == wallOfFireKey {
		req.Wall = &playv1.SpellWall{Direction: toward(1, 0), Side: playv1.WallSide_WALL_SIDE_LEFT}
	}
	res, err := u.combat.PreviewSpellArea(t.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

// withoutIDs is the preview with the targets' ids blanked: they differ from one world to the other.
func withoutIDs(res *playv1.PreviewSpellAreaResponse) *playv1.PreviewSpellAreaResponse {
	if res == nil {
		return nil
	}
	out := proto.CloneOf(res)
	for _, tg := range out.GetTargets() {
		tg.CombatantId = ""
	}
	return out
}

// wantSameRefusal fails unless both worlds refused, and in the same words.
func wantSameRefusal(t *testing.T, call string, small, large error, want connect.Code) {
	t.Helper()
	wantCode(t, call+" on the small map", small, want)
	wantCode(t, call+" on the large map", large, want)
	if small.Error() != large.Error() {
		t.Errorf("%s: the small map refuses with %q, the large with %q", call, small, large)
	}
}

func TestAPointPastTheEdgeReadsAsAnySquareNotSeen(t *testing.T) {
	t.Parallel()
	small, large := edgeFight(t, false), edgeFight(t, true)
	for _, tt := range []struct {
		name           string
		spell          string
		slot, col, row int32
		behindAWall    bool // a wall the player knows stands before the point
	}{
		{name: "a sphere around corners on a square of the large map alone", spell: fireball, slot: 3, col: 26, row: 7},
		{name: "a sphere around corners near the edge of the small map", spell: fireball, slot: 3, col: 23, row: 7},
		{name: "a sphere near the edge of the small map", spell: sleepSpell, slot: 1, col: 22, row: 7},
		{name: "a sphere past the west edge", spell: fireball, slot: 3, col: -2, row: 7},
		{name: "a sleep past the west edge", spell: sleepSpell, slot: 1, col: -2, row: 7},
		{name: "a flaming sphere past the west edge", spell: flamingSphereKey, slot: 2, col: -2, row: 7},
		{name: "a wall near the edge of the small map", spell: wallOfFireKey, slot: 4, col: 20, row: 7},
		{name: "a wall on a square of the large map alone", spell: wallOfFireKey, slot: 4, col: 26, row: 7},
		{name: "a negative row", spell: fireball, slot: 3, col: 4, row: -2, behindAWall: true},
	} {
		a, errSmall := small.pointPreview(t, small.ana, tt.spell, tt.slot, tt.col, tt.row)
		b, errLarge := large.pointPreview(t, large.ana, tt.spell, tt.slot, tt.col, tt.row)
		if errSmall != nil || errLarge != nil {
			t.Errorf("%s: error = %v on the small map, %v on the large", tt.name, errSmall, errLarge)
			continue
		}
		if !proto.Equal(withoutIDs(a), withoutIDs(b)) {
			t.Errorf("%s: the small map answers %v, the large %v", tt.name, a, b)
		}
		if !tt.behindAWall && (a.GetMoved() || a.GetOrigin().GetCol() != tt.col || a.GetOrigin().GetRow() != tt.row || len(a.GetSquares()) == 0) {
			t.Errorf("%s: preview = %v, want the point as picked", tt.name, a)
		}
	}

	wantSameAnswersPastTheNorthEdge(t, small, large)
}

// wantSameAnswersPastTheNorthEdge opens column 4 up to the north edge of both maps, so no wall stands between the caster
// and a point past it, and fails unless both answer alike.
func wantSameAnswersPastTheNorthEdge(t *testing.T, small, large *fogCave) {
	t.Helper()
	var column []*mapsv1.MapSquare
	for row := range int32(6) {
		column = append(column, &mapsv1.MapSquare{Col: 4, Row: row})
	}
	for _, f := range []*fogCave{small, large} {
		f.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 0, column...)
	}
	for spell, slot := range map[string]int32{fireball: 3, sleepSpell: 1, flamingSphereKey: 2} {
		a, errSmall := small.pointPreview(t, small.ana, spell, slot, 4, -2)
		b, errLarge := large.pointPreview(t, large.ana, spell, slot, 4, -2)
		if errSmall != nil || errLarge != nil {
			t.Errorf("%s past the north edge: error = %v on the small map, %v on the large", spell, errSmall, errLarge)
			continue
		}
		if !proto.Equal(withoutIDs(a), withoutIDs(b)) || a.GetMoved() || a.GetOrigin().GetCol() != 4 || a.GetOrigin().GetRow() != -2 {
			t.Errorf("%s past the north edge: the small map answers %v, the large %v, want both at the point as picked", spell, a, b)
		}
	}
}

func TestACastPastTheEdgeLandsOnTheLastSquare(t *testing.T) {
	t.Parallel()
	for _, larger := range []bool{false, true} {
		f := edgeFight(t, larger)
		preview, err := f.pointPreview(t, f.ana, flamingSphereKey, 2, -2, 7)
		if err != nil {
			t.Fatalf("PreviewSpellArea() error = %v", err)
		}
		wantAsPicked(t, "the preview", preview.GetOrigin(), -2, 7)
		key := newKey()
		for _, call := range []string{"the cast", "the retry"} {
			res := f.mustCastArea(t, f.ana, "Pensantus", flamingSphereKey, slotOfLevel(2), at(-2, 7), nil,
				func(r *playv1.CastSpellRequest) { r.IdempotencyKey = key })
			want := &playv1.SpellArea{Origin: preview.GetOrigin(), Squares: preview.GetSquares()}
			wantAsPicked(t, call, res.GetArea().GetOrigin(), -2, 7)
			if !proto.Equal(res.GetArea(), want) {
				t.Errorf("larger %v: %s answers the area %v, the preview %v", larger, call, res.GetArea(), want)
			}
		}
		if z := f.oneZone(t, f.master, flamingSphereKey); z.GetOrigin().GetCol() != 0 || z.GetOrigin().GetRow() != 7 {
			t.Errorf("larger %v: the sphere stands at %v, want (0,7)", larger, z.GetOrigin())
		}
		if got := usedSlots(f.vitals(t, f.pens), 2); got != 1 || !byLabel(t, f.get(t, f.master), "Pensantus").GetActionUsed() {
			t.Errorf("larger %v: %d slots of level 2 spent, want 1 and the action", larger, got)
		}
	}
}

func TestAWallNotSeenBeforeTheEdgeStopsThePointFirst(t *testing.T) {
	t.Parallel()
	for _, larger := range []bool{false, true} {
		f := edgeFight(t, larger)
		f.paintWall(t, 19, 7)
		if f.visionState(t, f.ana, 19, 7) != 0 || f.seesSquare(t, f.ana, 19, 7) {
			t.Fatal("Pensantus's player knows the wall, so the test proves nothing")
		}
		preview, err := f.pointPreview(t, f.ana, fireball, 3, 26, 7)
		if err != nil {
			t.Fatalf("PreviewSpellArea() error = %v", err)
		}
		if preview.GetMoved() || preview.GetOrigin().GetCol() != 26 {
			t.Errorf("larger %v: preview = %v, want the point as picked", larger, preview)
		}
		res := f.mustCastArea(t, f.ana, "Pensantus", fireball, slotOfLevel(3), at(26, 7), nil)
		if got := res.GetArea().GetOrigin(); got.GetCol() != 26 || got.GetRow() != 7 {
			t.Errorf("larger %v: the cast's answer puts the area at %v, want the point as picked", larger, got)
		}
		hit := f.castTargetsOf(t, res.GetEncounter())
		if hit["Goblin 1"] == nil || hit["Goblin 2"] != nil {
			t.Errorf("larger %v: the Fireball hit %v, want it on the near side of the wall: Goblin 1 and not Goblin 2", larger, hit)
		}
	}
}

// wantMissingFt fails unless each refusal says the point is out of range by the feet.
func wantMissingFt(t *testing.T, call string, feet int32, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if got := wantBlockedBy(t, call, err, outOfReach); got.GetMissingFt() != feet {
			t.Errorf("%s: missing_ft = %d, want %d", call, got.GetMissingFt(), feet)
		}
	}
}

// wantAsPicked fails unless the origin is the square picked.
func wantAsPicked(t *testing.T, call string, got *playv1.SpellOrigin, col, row int32) {
	t.Helper()
	if got.GetCol() != col || got.GetRow() != row {
		t.Errorf("%s puts the area at %v, want the point as picked", call, got)
	}
}

// visionState is the code GetMapVision gives the player's square: 0 is one they know nothing of.
func (f *fogCave) visionState(t *testing.T, u *user, col, row int) byte {
	t.Helper()
	res, err := f.mapsAs(u).GetMapVision(t.Context(), connect.NewRequest(&mapsv1.GetMapVisionRequest{CampaignId: f.campaignID, MapId: f.mapID}))
	if err != nil {
		t.Fatalf("GetMapVision() error = %v", err)
	}
	n := row*int(res.Msg.GetGridColumns()) + col
	return res.Msg.GetStates()[n/2] >> (4 * (n % 2)) & 0xf
}

// A wall the player knows, one seen because a square next to it is seen, stops the preview before it.
func TestAWallSeenBeforeTheEdgeStopsThePreviewThere(t *testing.T) {
	t.Parallel()
	for _, larger := range []bool{false, true} {
		f := edgeFight(t, larger)
		f.paintWall(t, 17, 7)
		if f.visionState(t, f.ana, 17, 7) == 0 {
			t.Fatal("Pensantus's player knows nothing of the wall, so the test proves nothing")
		}
		preview, err := f.pointPreview(t, f.ana, fireball, 3, 26, 7)
		if err != nil {
			t.Fatalf("PreviewSpellArea() error = %v", err)
		}
		if got := preview.GetOrigin(); !preview.GetMoved() || got.GetCol() != 16 || got.GetRow() != 7 {
			t.Errorf("larger %v: preview = %v, want it moved to (16,7)", larger, preview)
		}
	}
}

func TestAPointPastTheEdgeIsRefusedAsAnySquareNotSeen(t *testing.T) {
	t.Parallel()
	small, large := edgeFight(t, false), edgeFight(t, true)
	cast := func(f *fogCave, u *user, col, row int32) error {
		_, err := f.castArea(t, u, "Pensantus", flamingSphereKey, slotOfLevel(2), at(col, row), nil)
		return err
	}
	preview := func(f *fogCave, u *user, col, row int32) error {
		_, err := f.pointPreview(t, u, flamingSphereKey, 2, col, row)
		return err
	}
	for name, call := range map[string]func(*fogCave, *user, int32, int32) error{"preview": preview, "cast": cast} {
		// Out of range: 22 squares where the sphere reaches 12.
		a, b := call(small, small.ana, 26, 7), call(large, large.ana, 26, 7)
		wantSameRefusal(t, name+" out of range", a, b, connect.CodeFailedPrecondition)
		wantMissingFt(t, name+" out of range", 50, a, b)
		for _, far := range [][2]int32{{1001, 7}, {4, -1001}} {
			wantSameRefusal(t, name+" farther than any map", call(small, small.ana, far[0], far[1]), call(large, large.ana, far[0], far[1]), connect.CodeInvalidArgument)
		}
		wantCode(t, name+" by the master past the edge", call(small, small.master, -1, 7), connect.CodeInvalidArgument)
		wantCode(t, name+" by the master past the edge", call(small, small.master, 26, 7), connect.CodeInvalidArgument)
	}
	// The same square is one of the large map, so the two maps do differ.
	if err := preview(large, large.master, 26, 7); err != nil {
		t.Errorf("the master's preview on the large map error = %v, want it on the map", err)
	}
}

// beamOnMapOfSize casts the Moonbeam at (10,7) on the fog map of the size asked and waits for Toren's next turn.
func beamOnMapOfSize(t *testing.T, larger bool) (*fogCave, string) {
	t.Helper()
	f := onMapOfSize(t, druidCave(t), larger)
	f.groupVision(t, false)
	f.zoneFight(t)
	f.mustCastArea(t, f.caio, "Toren", moonbeamKey, slotOfLevel(2), at(10, 7), nil)
	zone := f.oneZone(t, f.master, moonbeamKey).GetId()
	f.nextTurnOf(t, "Toren")
	return f, zone
}

// wantSameMovePreviews fails unless both maps preview the beam's move past the edge, or near it, at the point picked.
func wantSameMovePreviews(t *testing.T, small, large *fogCave, beamSmall, beamLarge string) {
	t.Helper()
	for _, to := range [][2]int32{{-2, 7}, {26, 7}, {23, 7}} {
		a, errSmall := small.previewMove(t, small.caio, beamSmall, to[0], to[1], false)
		b, errLarge := large.previewMove(t, large.caio, beamLarge, to[0], to[1], false)
		if errSmall != nil || errLarge != nil {
			t.Errorf("preview of the move to %v: error = %v on the small map, %v on the large", to, errSmall, errLarge)
			continue
		}
		if !proto.Equal(a, b) || a.GetOrigin().GetCol() != to[0] || a.GetOrigin().GetRow() != to[1] {
			t.Errorf("preview of the move to %v = %v on the small map, %v on the large, want the point as picked", to, a, b)
		}
	}
}

func TestTheMoveOfAKeptAreaPastTheEdge(t *testing.T) {
	t.Parallel()
	small, beamSmall := beamOnMapOfSize(t, false)
	large, beamLarge := beamOnMapOfSize(t, true)
	wantSameMovePreviews(t, small, large, beamSmall, beamLarge)
	for name, to := range map[string]struct {
		col, row int32
		code     connect.Code
	}{"out of range": {26, 7, connect.CodeFailedPrecondition}, "farther than any map": {1001, 7, connect.CodeInvalidArgument}} {
		_, errSmall := small.moveBeam(t, small.caio, beamSmall, to.col, to.row)
		_, errLarge := large.moveBeam(t, large.caio, beamLarge, to.col, to.row)
		wantSameRefusal(t, name, errSmall, errLarge, to.code)
		if to.code == connect.CodeFailedPrecondition {
			wantMissingFt(t, name, 20, errSmall, errLarge)
		}
	}
	_, err := small.moveBeam(t, small.master, beamSmall, -2, 7, byCaster())
	wantCode(t, "the master past the edge", err, connect.CodeInvalidArgument)

	req := &playv1.MoveSpellZoneRequest{CampaignId: small.campaignID, EncounterId: small.get(t, small.master).GetId(), ZoneId: beamSmall, Origin: at(-2, 7), IdempotencyKey: newKey()}
	for range 2 {
		if _, err := small.caio.combat.MoveSpellZone(t.Context(), connect.NewRequest(req)); err != nil {
			t.Fatalf("MoveSpellZone() past the edge error = %v", err)
		}
	}
	if got := small.oneZone(t, small.master, moonbeamKey).GetOrigin(); got.GetCol() != 0 || got.GetRow() != 7 {
		t.Errorf("the beam stands at %v, want (0,7), the last square of the line", got)
	}
	if !byLabel(t, small.get(t, small.master), "Toren").GetActionUsed() {
		t.Error("the move did not spend the action")
	}
}

func TestTheMoveOfASpherePastTheEdge(t *testing.T) {
	t.Parallel()
	var previews []*playv1.PreviewSpellZoneMoveResponse
	for _, larger := range []bool{false, true} {
		f := onMapOfSize(t, sphereCave(t), larger)
		f.groupVision(t, false)
		f.zoneFight(t)
		f.castSphere(t, 2, 2, 8)
		f.nextTurnOf(t, "Toren")
		res, err := f.previewMove(t, f.caio, f.sphereID(t), -2, 8, false)
		if err != nil {
			t.Fatalf("PreviewSpellZoneMove() past the edge error = %v", err)
		}
		previews = append(previews, res)
		f.mustMoveSphere(t, f.caio, -2, 8)
		f.wantSphereAt(t, 0, 8, false, true)
	}
	if !proto.Equal(previews[0], previews[1]) || previews[0].GetOrigin().GetCol() != -2 {
		t.Errorf("previews = %v and %v, want both at the point as picked", previews[0], previews[1])
	}
}

// The cast asked again with the same key after the combat ended carries no drawing for a player: nothing then says what
// they know of the map.
func TestACastRepeatedAfterTheCombatEndedHasNoDrawing(t *testing.T) {
	t.Parallel()
	f := edgeFight(t, false)
	f.paintWall(t, 19, 7)
	e := f.get(t, f.master)
	req := &playv1.CastSpellRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), CasterId: f.id(t, "Pensantus"), SpellKey: fireball, Slot: slotOfLevel(3),
		Area: &playv1.CastSpellRequest_Origin{Origin: at(26, 7)}, IdempotencyKey: newKey(),
	}
	first, err := f.ana.combat.CastSpell(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	if got := first.Msg.GetArea().GetOrigin(); got.GetCol() != 26 || got.GetRow() != 7 {
		t.Fatalf("the cast puts the area at %v, want the point as picked", got)
	}
	f.endCombat(t, e)
	again, err := f.ana.combat.CastSpell(t.Context(), connect.NewRequest(req))
	if err != nil {
		t.Fatalf("CastSpell() again error = %v", err)
	}
	if again.Msg.GetCast() == nil || again.Msg.GetArea() != nil {
		t.Errorf("the repeated cast = %v with the area %v, want the cast and no drawing", again.Msg.GetCast(), again.Msg.GetArea())
	}
}
