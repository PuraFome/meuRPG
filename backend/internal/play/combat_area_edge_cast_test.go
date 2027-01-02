package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// More of the rule of combat_area_edge_test.go: without the fog of war, the casts of a wall and of a spell that spreads
// around corners, and a cast that waits for a Counterspell. These tests need the database.

// Without the fog the map shows its edge, so the preview says the point was moved.
func TestAPointPastTheEdgeWithoutFogMovesToTheLastSquare(t *testing.T) {
	t.Parallel()
	c := edgeCave(t)
	c.startAtWestEnd(t)
	preview, err := c.preview(t, c.ana, "Pensantus", flamingSphereKey, slotOfLevel(2), at(-2, 7), nil)
	if err != nil {
		t.Fatalf("PreviewSpellArea() error = %v", err)
	}
	if got := preview.GetOrigin(); !preview.GetMoved() || got.GetCol() != 0 || got.GetRow() != 7 {
		t.Errorf("preview = %v, want it moved to (0,7)", preview)
	}
	res := c.mustCastArea(t, c.ana, "Pensantus", flamingSphereKey, slotOfLevel(2), at(-2, 7), nil)
	if want := (&playv1.SpellArea{Origin: preview.GetOrigin(), Squares: preview.GetSquares()}); !proto.Equal(res.GetArea(), want) {
		t.Errorf("the cast answers the area %v, the preview %v", res.GetArea(), want)
	}
}

// Without the fog the kept area is not moved to a square the map does not have.
func TestTheMoveOfAKeptAreaPastTheEdgeWithoutFogIsRefused(t *testing.T) {
	t.Parallel()
	f, z := beamByTheMap(t, false)
	const msg = "origin must be a free square of the map"
	_, err := f.previewMove(t, f.caio, z.GetId(), -2, 7, false)
	wantRefusal(t, "the preview past the edge", err, connect.CodeInvalidArgument, msg)
	_, err = f.moveBeam(t, f.caio, z.GetId(), -2, 7)
	wantRefusal(t, "the move past the edge", err, connect.CodeInvalidArgument, msg)
}

func TestACastOfAWallOrAroundCornersPastTheEdgeAnswersAsThePreview(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		spell string
		slot  int32
		wall  *playv1.SpellWall
	}{
		{wallOfFireKey, 4, &playv1.SpellWall{Direction: toward(1, 0), Side: playv1.WallSide_WALL_SIDE_LEFT}},
		{fireball, 3, nil},
	} {
		f := edgeFight(t, false)
		preview, err := f.pointPreview(t, f.ana, tt.spell, tt.slot, 26, 7)
		if err != nil {
			t.Fatalf("PreviewSpellArea(%s) error = %v", tt.spell, err)
		}
		res := f.mustCastArea(t, f.ana, "Pensantus", tt.spell, slotOfLevel(tt.slot), at(26, 7), nil,
			func(r *playv1.CastSpellRequest) { r.Wall = tt.wall })
		if want := (&playv1.SpellArea{Origin: preview.GetOrigin(), Squares: preview.GetSquares()}); !proto.Equal(res.GetArea(), want) {
			t.Errorf("%s: the cast answers the area %v, the preview %v", tt.spell, res.GetArea(), want)
		}
	}
}

// A cast past the edge held by a Counterspell is still its player's when the master answers: the point is taken, and
// lands on the last square of the line.
func TestAHeldCastPastTheEdgeLandsWhenTheMasterLetsItPass(t *testing.T) {
	t.Parallel()
	f := edgeFight(t, false)
	e := f.get(t, f.master)
	f.h.roller.queue(1)
	f.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count = mageKey, 1 })
	f.mustMove(t, f.master, "Mago", 4, 8)
	if _, err := f.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), CombatantId: f.id(t, "Mago"), IdempotencyKey: newKey(), Hidden: false,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(Mago) error = %v", err)
	}
	res := f.mustCastArea(t, f.ana, "Pensantus", fireball, slotOfLevel(3), at(26, 7), nil)
	w := f.windowOf(t, f.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if res.GetCast() != nil || w == nil {
		t.Fatalf("CastSpell() = %v with the window %v, want a held cast", res.GetCast(), w)
	}
	f.mustAnswer(t, f.master, e, w.GetId(), passAnswer)
	hit := f.castTargetsOf(t, f.get(t, f.master))
	if hit["Goblin 2"] == nil || hit["Goblin 1"] != nil {
		t.Errorf("the Fireball hit %v, want it at the end of the line: Goblin 2 and not Goblin 1", hit)
	}
	if got := usedSlots(f.vitals(t, f.pens), 3); got != 1 || !byLabel(t, f.get(t, f.master), "Pensantus").GetActionUsed() {
		t.Errorf("%d slots of level 3 spent, want 1 and the action", got)
	}
}
