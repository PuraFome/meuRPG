package play

import (
	"fmt"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/undotest"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
)

// The move of the Flaming Sphere (SRD 5.1): a bonus action rolls it up to 30 feet in a straight line, a wall stops it,
// and the preview says where it would stop. The ram is in zones_sphere_ram_test.go. These tests need the database
// (MEURPG_TEST_DATABASE_URL). The cave is combat_move_test.go's: rows 7 and 8 are open from column 0 to 22, and row 6
// is rock from column 7 to 15.

const usedBonus = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_BONUS_ACTION_USED

const outOfReach = playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH

const ruleBonusUsed = playv1.MasterRule_MASTER_RULE_BONUS_ACTION_USED

// sphereAt casts the sphere on (col,7) in zoneFight and waits for Toren's next turn, with the action and the bonus
// action free. The ogre and the goblin are toughened.
func sphereAt(t *testing.T, col int32) *cave {
	t.Helper()
	c := sphereCave(t)
	c.zoneFight(t)
	c.toughen(t, "Ogro")
	c.toughen(t, "Goblin")
	c.castSphere(t, 2, col, 7)
	c.nextTurnOf(t, "Toren")
	return c
}

func (c *cave) sphereID(t *testing.T) string {
	t.Helper()
	return c.oneZone(t, c.master, flamingSphereKey).GetId()
}

func (c *cave) moveSphere(t *testing.T, u *user, col, row int32, edit ...func(*playv1.MoveSpellZoneRequest)) (*playv1.MoveSpellZoneResponse, error) {
	t.Helper()
	return c.moveBeam(t, u, c.sphereID(t), col, row, edit...)
}

func (c *cave) mustMoveSphere(t *testing.T, u *user, col, row int32, edit ...func(*playv1.MoveSpellZoneRequest)) *playv1.MoveSpellZoneResponse {
	t.Helper()
	res, err := c.moveSphere(t, u, col, row, edit...)
	if err != nil {
		t.Fatalf("MoveSpellZone(sphere to %d,%d) error = %v", col, row, err)
	}
	return res
}

// wantSphereAt checks where the master reads the sphere, and whether Toren's action and bonus action are used.
func (c *cave) wantSphereAt(t *testing.T, col, row int32, action, bonus bool) {
	t.Helper()
	z := c.oneZone(t, c.master, flamingSphereKey)
	if got := squareKeys(z.GetSquares()); !slices.Equal(got, [][2]int32{{col, row}}) {
		t.Errorf("the sphere stands on %v, want (%d,%d)", got, col, row)
	}
	toren := byLabel(t, c.get(t, c.master), "Toren")
	if toren.GetActionUsed() != action || toren.GetBonusActionUsed() != bonus {
		t.Errorf("Toren used action %v, bonus action %v; want %v, %v", toren.GetActionUsed(), toren.GetBonusActionUsed(), action, bonus)
	}
}

func (c *cave) wantNearSquares(t *testing.T, want [][2]int32) {
	t.Helper()
	if got := squareKeys(c.oneZone(t, c.master, flamingSphereKey).GetNearSquares()); !slices.Equal(got, want) {
		t.Errorf("near squares = %v, want %v", got, want)
	}
}

// corridorAround are the squares near a sphere at (col,7), for a column from 8 to 14: the row above is rock.
func corridorAround(col int32, without ...[2]int32) [][2]int32 {
	return around(col, 7, append(without, [2]int32{col - 1, 6}, [2]int32{col, 6}, [2]int32{col + 1, 6})...)
}

// atSixteen are the squares near a sphere at (16,7): only (15,6) is rock.
func atSixteen() [][2]int32 { return around(16, 7, [2]int32{15, 6}) }

// The player moves the sphere 30 feet with a bonus action: the action stays, the near squares and the near creatures
// are those of the new place, and nobody is asked a save.
func TestMovingTheSphereSpendsABonusActionAndAsksNobody(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", 9, 8) // 5 feet from where the sphere goes
	c.mustMoveSphere(t, c.caio, 10, 7)      // over Pensantus at (12,7)
	c.wantSphereAt(t, 10, 7, false, true)
	c.wantNearSquares(t, corridorAround(10))
	c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Goblin")
	c.wantHP(t, "Goblin", 90)
	if lines := c.catchLines(t, c.master, flamingSphereKey); len(lines) != 0 {
		t.Errorf("lines = %v, want none", lines)
	}
	for _, u := range []*user{c.master, c.ana} {
		if w := c.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE); w != nil {
			t.Errorf("a save is asked: %v", w)
		}
	}
}

// The second move of the turn finds the bonus action spent: the player is refused, the master acting for the caster is
// warned and may confirm.
func TestASecondMoveOfTheSphereNeedsTheBonusAction(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMoveSphere(t, c.caio, 12, 8)
	_, err := c.moveSphere(t, c.caio, 13, 8)
	wantBlockedBy(t, "the second move", err, usedBonus)
	_, err = c.moveSphere(t, c.master, 13, 8, byCaster())
	wantMasterWarned(t, "MoveSpellZone by_caster", err, brk(ruleBonusUsed, 0, ""))
	c.wantSphereAt(t, 12, 8, false, true)
	c.mustMoveSphere(t, c.master, 13, 8, byCaster(ruleBonusUsed))
	c.wantSphereAt(t, 13, 8, false, true)
}

// Past 30 feet the player is refused with the feet missing and nothing is spent; the master acting for the caster is
// warned.
func TestTheSphereMovesUpToThirtyFeet(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	_, err := c.moveSphere(t, c.caio, 9, 7) // 35 feet
	if b := wantBlockedBy(t, "35 feet", err, outOfReach); b.GetMissingFt() != 5 {
		t.Errorf("missing_ft = %d, want 5", b.GetMissingFt())
	}
	_, err = c.moveSphere(t, c.master, 9, 7, byCaster())
	wantMasterWarned(t, "MoveSpellZone by_caster", err, brk(ruleSpellRange, 5, ""))
	c.wantSphereAt(t, 16, 7, false, false)
	c.mustMoveSphere(t, c.master, 9, 7, byCaster(ruleSpellRange))
	c.wantSphereAt(t, 9, 7, false, true)
}

// The master's card move has no range and no cost, and no wall stops it.
func TestTheCardsMoveOfTheSphereIsFree(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.terrain.addWalls(wsq(13, 7), wsq(13, 8))
	c.mustMoveSphere(t, c.master, 1, 7)
	c.wantSphereAt(t, 1, 7, false, false)
}

// A wall on the line stops the sphere on the last square before it, and the bonus action is spent, also when the sphere
// cannot leave its square.
func TestAWallStopsTheSphere(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		wall, stop int32
		near       [][2]int32
	}{
		"on the way":   {13, 14, corridorAround(14, [2]int32{13, 7})},
		"beside it":    {15, 16, around(16, 7, [2]int32{15, 6}, [2]int32{15, 7})},
		"just past it": {14, 15, around(15, 7, [2]int32{14, 6}, [2]int32{15, 6}, [2]int32{14, 7})},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := sphereAt(t, 16)
			c.terrain.addWalls(wsq(int(tt.wall), 7)) // after the cast: the point of a cast needs a line of effect
			c.mustMoveSphere(t, c.caio, 10, 7)
			c.wantSphereAt(t, tt.stop, 7, false, true)
			c.wantNearSquares(t, tt.near)
		})
	}
}

// A wall the player does not know: the preview reads the line as open, and the move stops before the wall.
func TestAWallThePlayerDoesNotKnowStopsTheMoveAndNotThePreview(t *testing.T) {
	t.Parallel()
	f := newFogCaveWith(t, sphereCave(t))
	f.groupVision(t, false)
	c := f.cave
	c.zoneFight(t)
	c.castSphere(t, 2, 10, 7)
	c.nextTurnOf(t, "Toren")
	f.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 1, &mapsv1.MapSquare{Col: 15, Row: 7}) // past the torch's 40 feet from (5,7)
	if f.seesSquare(t, c.caio, 15, 7) {
		t.Fatal("Toren's player sees the wall, so the test proves nothing")
	}
	res := c.mustPreviewMove(t, c.caio, 16, 7, false)
	wantPreview(t, res, previewWant{col: 16, row: 7, distance: 30})
	c.mustMoveSphere(t, c.caio, 16, 7)
	c.wantSphereAt(t, 14, 7, false, true)
}

func (c *cave) previewMove(t *testing.T, u *user, zone string, col, row int32, byCaster bool) (*playv1.PreviewSpellZoneMoveResponse, error) {
	t.Helper()
	res, err := u.combat.PreviewSpellZoneMove(t.Context(), connect.NewRequest(&playv1.PreviewSpellZoneMoveRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: zone, Origin: at(col, row), ByCaster: byCaster,
	}))
	if err != nil {
		return nil, err
	}
	return res.Msg, nil
}

func (c *cave) mustPreviewMove(t *testing.T, u *user, col, row int32, byCaster bool) *playv1.PreviewSpellZoneMoveResponse {
	t.Helper()
	res, err := c.previewMove(t, u, c.sphereID(t), col, row, byCaster)
	if err != nil {
		t.Fatalf("PreviewSpellZoneMove(%d,%d) error = %v", col, row, err)
	}
	return res
}

// previewWant is what a preview of the sphere answers; rammed is a combatant id.
type previewWant struct {
	col, row, distance, missing int32
	rammed                      string
	wall                        bool
}

func wantPreview(t *testing.T, res *playv1.PreviewSpellZoneMoveResponse, w previewWant) {
	t.Helper()
	if got := [2]int32{res.GetOrigin().GetCol(), res.GetOrigin().GetRow()}; got != [2]int32{w.col, w.row} {
		t.Errorf("origin = %v, want (%d,%d)", got, w.col, w.row)
	}
	if got := squareKeys(res.GetSquares()); !slices.Equal(got, [][2]int32{{w.col, w.row}}) {
		t.Errorf("squares = %v, want the origin alone", got)
	}
	if res.GetDistanceFt() != w.distance || res.GetMissingFt() != w.missing || res.GetStoppedByWall() != w.wall || res.GetRammedId() != w.rammed {
		t.Errorf("distance %d, missing %d, wall %v, rammed %q; want %d, %d, %v, %q", res.GetDistanceFt(), res.GetMissingFt(),
			res.GetStoppedByWall(), res.GetRammedId(), w.distance, w.missing, w.wall, w.rammed)
	}
}

// The preview answers where the sphere would stop, for the caster's player and for the master acting for them, and
// writes nothing.
func TestThePreviewOfTheSphereMove(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", 11, 7) // Pensantus stands at (12,7)
	c.terrain.addWalls(wsq(9, 8))
	events := c.events(t)
	for _, tt := range []struct {
		name     string
		col, row int32
		want     previewWant
		near     [][2]int32
	}{
		{"open floor", 10, 7, previewWant{col: 10, row: 7, distance: 30}, corridorAround(10, [2]int32{9, 8})},
		{"a creature", 11, 7, previewWant{col: 13, row: 7, distance: 25, rammed: c.id(t, "Goblin")}, nil},
	} {
		for who, u := range map[string]*user{"caio": c.caio, "master": c.master} {
			res := c.mustPreviewMove(t, u, tt.col, tt.row, u == c.master)
			t.Logf("%s by %s", tt.name, who)
			wantPreview(t, res, tt.want)
			if tt.near != nil && !slices.Equal(squareKeys(res.GetNearSquares()), tt.near) {
				t.Errorf("%s: near squares = %v, want %v", tt.name, squareKeys(res.GetNearSquares()), tt.near)
			}
		}
	}
	far := c.mustPreviewMove(t, c.caio, 9, 7, false)
	if far.GetDistanceFt() != 35 || far.GetMissingFt() != 5 {
		t.Errorf("past the range: distance %d, missing %d, want 35, 5", far.GetDistanceFt(), far.GetMissingFt())
	}
	if got := c.events(t); got != events {
		t.Errorf("%d events after the previews, want %d: a preview writes nothing", got, events)
	}
	c.wantSphereAt(t, 16, 7, false, false)
	c.wantHP(t, "Goblin", 90)
}

func TestThePreviewOfTheSphereMoveStopsAtAWall(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", 11, 7)
	c.terrain.addWalls(wsq(13, 7))
	res := c.mustPreviewMove(t, c.caio, 11, 7, false) // the creature past the wall is not rammed
	wantPreview(t, res, previewWant{col: 14, row: 7, distance: 25, wall: true})
	if got, want := squareKeys(res.GetNearSquares()), corridorAround(14, [2]int32{13, 7}); !slices.Equal(got, want) {
		t.Errorf("near squares = %v, want %v", got, want)
	}
	// The card's move of the master goes through the wall.
	card := c.mustPreviewMove(t, c.master, 10, 7, false)
	if card.GetOrigin().GetCol() != 10 || card.GetStoppedByWall() || card.GetMissingFt() != 0 {
		t.Errorf("the card's preview = %v, want (10,7) with no wall and nothing missing", card)
	}
}

// A player who does not play the caster gets the refusal of the move itself.
func TestThePreviewOfTheSphereMoveIsRefusedAsTheMoveIs(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	_, moved := c.moveSphere(t, c.ana, 14, 7)
	_, previewed := c.previewMove(t, c.ana, c.sphereID(t), 14, 7, false)
	wantCode(t, "another player's move", moved, connect.CodePermissionDenied)
	wantCode(t, "another player's preview", previewed, connect.CodePermissionDenied)
	if moved.Error() != previewed.Error() {
		t.Errorf("the preview refuses with %q, the move with %q", previewed, moved)
	}
	_, err := c.caio.combat.PreviewSpellZoneMove(t.Context(), connect.NewRequest(&playv1.PreviewSpellZoneMoveRequest{
		CampaignId: c.campaignID, EncounterId: c.get(t, c.master).GetId(), ZoneId: c.sphereID(t),
	}))
	wantCode(t, "a preview with no square", err, connect.CodeInvalidArgument)
}

// The preview of the Moonbeam is the picked square, the squares the beam would cover and the distance.
func TestThePreviewOfTheMoonbeamMove(t *testing.T) {
	t.Parallel()
	c, z := nextBeam(t) // at (18,7)
	events := c.events(t)
	res, err := c.previewMove(t, c.caio, z.GetId(), 12, 7, false) // on Pensantus
	if err != nil {
		t.Fatalf("PreviewSpellZoneMove() error = %v", err)
	}
	if res.GetOrigin().GetCol() != 12 || res.GetOrigin().GetRow() != 7 || res.GetDistanceFt() != 30 || res.GetMissingFt() != 0 || res.GetRammedId() != "" || len(res.GetNearSquares()) != 0 || res.GetStoppedByWall() {
		t.Errorf("preview = %v, want (12,7), 30 feet, nothing missing, nobody rammed", res)
	}
	far, err := c.previewMove(t, c.caio, z.GetId(), 3, 7, false)
	if err != nil || far.GetDistanceFt() != 75 || far.GetMissingFt() != 15 {
		t.Errorf("preview 75 feet away = %v, %v, want 75 feet, 15 missing", far, err)
	}
	if got := c.events(t); got != events {
		t.Errorf("%d events after the previews, want %d", got, events)
	}
	c.h.roller.queue(5, 5, 5)
	c.mustMoveBeam(t, c.caio, z.GetId(), 12, 7)
	if got, want := squareKeys(res.GetSquares()), squareKeys(c.oneZone(t, c.master, moonbeamKey).GetSquares()); !slices.Equal(got, want) {
		t.Errorf("preview squares = %v, the moved beam covers %v", got, want)
	}
}

// theatreSphere is the sphere cast without a map by Toren on the ogre, on the same turn: the bonus action is free.
func theatreSphere(t *testing.T) *cave {
	t.Helper()
	c := sphereCave(t)
	c.theatreZoneFight(t)
	c.toughen(t, "Ogro")
	c.toughen(t, "Goblin")
	c.castListed(t, c.caio, "Toren", flamingSphereKey, 2, "Ogro")
	return c
}

func (c *cave) rammed(t *testing.T, label string) func(*playv1.MoveSpellZoneRequest) {
	t.Helper()
	id := c.id(t, label)
	return func(r *playv1.MoveSpellZoneRequest) { r.RammedId = id }
}

// Without a map a move names who the sphere hits, if anyone: only that creature is near it after.
func TestTheSphereMovesWithoutAMap(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		rammed string
		near   []string
		hp     int32
		lines  []string
	}{
		"onto nobody": {"", nil, 90, nil},
		"into one":    {"Goblin", []string{"Goblin"}, 80, []string{"zone_ram"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := theatreSphere(t)
			c.moveTheatreSphere(t, tt.rammed)
			z := c.oneZone(t, c.master, flamingSphereKey)
			c.wantIDs(t, "near", z.GetNearIds(), tt.near...)
			c.wantIDs(t, "occupants", z.GetOccupantIds())
			c.wantHP(t, "Ogro", 90)
			c.wantHP(t, "Goblin", tt.hp)
			if got := c.zoneReasons(t, flamingSphereKey); !slices.Equal(got, tt.lines) {
				t.Errorf("reasons = %v, want %v", got, tt.lines)
			}
			if !byLabel(t, c.get(t, c.master), "Toren").GetBonusActionUsed() {
				t.Error("the bonus action is not used")
			}
		})
	}
}

// moveTheatreSphere is the caster's move without a map, into the creature ("" for nobody). Every die shows 5 (moveIDs):
// the goblin fails its save and takes 10.
func (c *cave) moveTheatreSphere(t *testing.T, rammed string) {
	t.Helper()
	var edit []func(*playv1.MoveSpellZoneRequest)
	if rammed != "" {
		edit = append(edit, c.rammed(t, rammed))
	}
	if _, err := c.moveIDs(t, c.caio, flamingSphereKey, nil, edit...); err != nil {
		t.Fatalf("MoveSpellZone() without a map error = %v", err)
	}
}

// Without a map: a creature the caller does not see is rammed no more than one that does not exist, a list is not how
// the sphere moves, and there is nothing to preview.
func TestTheSphereWithoutAMapRefusals(t *testing.T) {
	t.Parallel()
	c := theatreSphere(t)
	c.hide(t, "Goblin")
	_, hidden := c.moveIDs(t, c.caio, flamingSphereKey, nil, c.rammed(t, "Goblin"))
	wantCode(t, "ramming the hidden goblin", hidden, connect.CodeNotFound)
	_, unknown := c.moveIDs(t, c.caio, flamingSphereKey, nil, func(r *playv1.MoveSpellZoneRequest) { r.RammedId = newKey() })
	wantCode(t, "ramming nobody's id", unknown, connect.CodeNotFound)
	if hidden.Error() != unknown.Error() {
		t.Errorf("a hidden id is refused with %q, an unknown one with %q", hidden, unknown)
	}
	_, listed := c.moveIDs(t, c.caio, flamingSphereKey, []string{c.id(t, "Ogro")})
	wantCode(t, "combatant_ids for the sphere", listed, connect.CodeInvalidArgument)
	_, err := c.previewMove(t, c.caio, c.sphereID(t), 1, 1, false)
	wantCode(t, "PreviewSpellZoneMove without a map", err, connect.CodeInvalidArgument)
	c.wantIDs(t, "near", c.oneZone(t, c.master, flamingSphereKey).GetNearIds(), "Ogro")
	if byLabel(t, c.get(t, c.master), "Toren").GetBonusActionUsed() {
		t.Error("a refused move spent the bonus action")
	}
}

// rammed_id is for the sphere without a map only.
func TestRammedIDIsRefusedForTheMoonbeamAndOnAMap(t *testing.T) {
	t.Parallel()
	t.Run("the moonbeam without a map", func(t *testing.T) {
		t.Parallel()
		c := torenBeamNextTurn(t, "Ogro")
		_, err := c.moveIDs(t, c.caio, moonbeamKey, []string{c.id(t, "Ogro")}, c.rammed(t, "Ogro"))
		wantCode(t, "rammed_id for the moonbeam", err, connect.CodeInvalidArgument)
		c.wantTorenMove(t, false, "Ogro")
	})
	t.Run("the moonbeam on a map", func(t *testing.T) {
		t.Parallel()
		c, z := nextBeam(t)
		_, err := c.moveBeam(t, c.caio, z.GetId(), 14, 7, c.rammed(t, "Ogro"))
		wantCode(t, "rammed_id for the moonbeam on a map", err, connect.CodeInvalidArgument)
		c.wantBeamAt(t, 18, false)
	})
	t.Run("the sphere on a map", func(t *testing.T) {
		t.Parallel()
		c := sphereAt(t, 16)
		_, err := c.moveSphere(t, c.caio, 14, 7, c.rammed(t, "Ogro"))
		wantCode(t, "rammed_id for the sphere on a map", err, connect.CodeInvalidArgument)
		c.wantSphereAt(t, 16, 7, false, false)
	})
}

// The undo of a move puts back the place, the near squares and the bonus action.
func TestUndoOfAMoveOfTheSphere(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", 9, 8)
	w := newUndoWatch(t, c.armed)
	w.run(t, "a move of the sphere", nil, func() { c.mustMoveSphere(t, c.caio, 10, 7) })
	c.wantSphereAt(t, 16, 7, false, false)
	c.wantNearSquares(t, atSixteen())
}

// sphereMoveReads is what the other side reads of a move of the sphere from (16,7) to (11,7), with the hidden goblin on
// the given column of its row: the preview and the answer of the caster's player (not when the master acts), the
// combat and the log of both players, the table screen and how many events each player heard.
func sphereMoveReads(t *testing.T, goblinCol, goblinRow int32, actingFor bool) []string {
	t.Helper()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", goblinCol, goblinRow)
	c.hide(t, "Goblin")
	w := newUndoWatch(t, c.armed)
	subs := map[string]*live.Subscription{}
	for name, u := range map[string]*user{"caio": c.caio, "ana": c.ana} {
		sub, err := c.h.svc.hub.Subscribe(c.campaignID, live.Subscriber{UserID: u.id})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(sub.Close)
		subs[name] = sub
	}
	lines := c.moveAndRead(t, w, actingFor)
	for who, u := range map[string]*user{"caio": c.caio, "ana": c.ana} {
		read := proto.CloneOf(c.get(t, u))
		read.Revision = 0
		lines = append(lines, w.protoLines(t, who+"/combat", read)...)
		lines = append(lines, w.logLines(who, c.log(t, u, read))...)
		lines = append(lines, fmt.Sprintf("%s/events=%d", who, heard(subs[who])))
	}
	lines = append(lines, w.protoLines(t, "screen", c.mustGetScreen(t))...)
	c.wantSphereAt(t, 11, 7, false, true)
	slices.Sort(lines)
	return lines
}

// moveAndRead makes the move of sphereMoveReads and returns what the call of the caster's player answered.
func (c *cave) moveAndRead(t *testing.T, w *undoWatch, actingFor bool) []string {
	t.Helper()
	c.h.roller.queue(5, 2, 3)
	if actingFor {
		c.mustMoveSphere(t, c.master, 11, 7, byCaster())
		return nil
	}
	preview := c.mustPreviewMove(t, c.caio, 11, 7, false)
	wantPreview(t, preview, previewWant{col: 11, row: 7, distance: 25})
	answer := proto.CloneOf(c.mustMoveSphere(t, c.caio, 11, 7).GetEncounter())
	answer.Revision = 0
	return append(w.protoLines(t, "preview", preview), w.protoLines(t, "answer", answer)...)
}

// A hidden creature on the picked square changes nothing of what the players and the table screen read: the sphere goes
// on the square. The master acting for the caster sees with the caster's player's eyes too.
func TestTheSphereMoveTellsNothingOfAHiddenCreature(t *testing.T) {
	t.Parallel()
	for name, actingFor := range map[string]bool{"the player's move": false, "acting for the caster": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			on, away := sphereMoveReads(t, 11, 7, actingFor), sphereMoveReads(t, 20, 8, actingFor)
			if d := undotest.Difference(unnumbered(away), unnumbered(on)); len(d) != 0 {
				t.Errorf("with the hidden goblin on the square another thing is read:\n%v", d)
			}
		})
	}
}

// The hidden creature on the picked square is hit all the same, and the master reads it.
func TestTheSphereHitsAHiddenCreatureOnThePickedSquare(t *testing.T) {
	t.Parallel()
	c := sphereAt(t, 16)
	c.mustMove(t, c.master, "Goblin", 11, 7)
	c.hide(t, "Goblin")
	// The master acting for the caster reads the stop of the caster's eyes, and who is there with his own.
	res := c.mustPreviewMove(t, c.master, 11, 7, true)
	wantPreview(t, res, previewWant{col: 11, row: 7, distance: 25, rammed: c.id(t, "Goblin")})
	c.h.roller.queue(5, 2, 3)
	c.mustMoveSphere(t, c.caio, 11, 7)
	c.wantSphereAt(t, 11, 7, false, true)
	c.wantHP(t, "Goblin", 85)
	if got := c.zoneReasons(t, flamingSphereKey); !slices.Equal(got, []string{"zone_ram"}) {
		t.Errorf("the master's reasons = %v, want one zone_ram", got)
	}
	for _, u := range []*user{c.caio, c.ana} {
		if lines := c.catchLines(t, u, flamingSphereKey); len(lines) != 0 {
			t.Errorf("a player reads %v of the hidden goblin", lines)
		}
	}
}
