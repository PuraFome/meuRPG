package play

import (
	"context"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The undo of what squeezes a creature (#973), a form that grows, and the trap save of a rider whose player does not see
// its mount. These tests need the database.

// A grappler's walk into a corridor one square wide leaves both creatures squeezed, and the undo leaves nothing behind.
func TestSqueezeUndoOfADragIntoASmallerSpace(t *testing.T) {
	t.Parallel()
	c := bigPrisoner(t)
	c.execSQL(t, `UPDATE combatants SET size = 'large' WHERE id = $1`, c.id(t, "Toren"))
	c.terrain.addWalls(walkSq(12, 8), walkSq(13, 8), walkSq(14, 8), walkSq(15, 8))
	drag := func() {
		if _, err := c.move(t, c.caio, "Toren", 13, 7); err != nil {
			t.Fatalf("the drag error = %v", err)
		}
	}
	w := newUndoWatch(t, c.armed)
	w.run(t, "a drag into a smaller space", nil, drag)
	drag()
	for _, label := range []string{"Toren", "Goblin 1"} {
		if got := c.who(t, c.master, label); !got.GetSqueezed() {
			t.Errorf("%s on (%d, %d) is not squeezed", label, got.GetCol(), got.GetRow())
		}
	}
}

// A Large rider gets off a Huge mount where only a smaller space is left, and the undo leaves nothing behind.
func TestSqueezeUndoOfADismountIntoASmallerSpace(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.steed(t)
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.execSQL(t, `UPDATE combatants SET size = CASE WHEN id = $1 THEN 'huge' ELSE 'large' END WHERE id IN ($1, $2)`, c.id(t, "Ogro"), c.id(t, "Toren"))
	c.mustMove(t, c.master, "Ogro", 16, 2) // the open room: (16..18, 2..4)
	for row := 2; row <= 6; row++ {
		c.terrain.addWalls(walkSq(20, row))
	}
	c.terrain.addWalls(walkSq(16, 6), walkSq(17, 6), walkSq(18, 6), walkSq(19, 6))
	c.nextTurnOf(t, "Toren")
	off := func() {
		if _, err := c.dismountAs(t, c.caio, "Toren", 19, 2); err != nil {
			t.Fatalf("the dismount error = %v", err)
		}
	}
	w := newUndoWatch(t, c.armed)
	w.run(t, "a dismount into a smaller space", nil, off)
	off()
	if got := c.who(t, c.master, "Toren"); !got.GetSqueezed() {
		t.Errorf("Toren on (%d, %d) is not squeezed", got.GetCol(), got.GetRow())
	}
}

// A player's own walk into a corridor one square wide and back out of it, each undone, leaves nothing behind.
func TestSqueezeUndoOfAPlayersOwnWalk(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.execSQL(t, `UPDATE combatants SET size = 'large', speed_ft = 120 WHERE id = $1`, c.id(t, "Toren"))
	c.terrain.addWalls(walkSq(10, 8), walkSq(11, 8), walkSq(12, 8))
	walk := func(col int32) func() {
		return func() {
			if _, err := c.move(t, c.caio, "Toren", col, 7); err != nil {
				t.Fatalf("the walk to (%d, 7) error = %v", col, err)
			}
		}
	}
	squeezed := func() bool { return c.who(t, c.master, "Toren").GetSqueezed() }
	w := newUndoWatch(t, c.armed)
	w.run(t, "a walk into a smaller space", nil, walk(10))
	walk(10)()
	if !squeezed() {
		t.Fatal("Toren is not squeezed in the corridor")
	}
	w.run(t, "a walk out of a smaller space", nil, walk(8))
	walk(8)()
	if squeezed() {
		t.Error("Toren is squeezed on open floor")
	}
}

// A Large rider thrown off a Huge mount where only a smaller space is left squeezes there. A fall from a mount cannot be
// undone, so the log offers nothing to take back.
func TestSqueezeAFallIntoASmallerSpace(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	c.spaceFight(t)
	c.steed(t)
	c.mustMount(t, c.caio, "Toren", "Ogro")
	c.execSQL(t, `UPDATE combatants SET size = CASE WHEN id = $1 THEN 'huge' ELSE 'large' END WHERE id IN ($1, $2)`, c.id(t, "Ogro"), c.id(t, "Toren"))
	c.execSQL(t, `UPDATE encounters SET grid_columns = 24, grid_rows = 16 WHERE id = $1`, c.get(t, c.master).GetId()) // the floor's own size
	c.mustMove(t, c.master, "Ogro", 16, 2)
	var floor onlyFloor // the mount's (16..18, 2..4) and a corridor one square wide beside it
	for row := 2; row <= 4; row++ {
		for col := 16; col <= 19; col++ {
			floor = append(floor, walkSq(col, row))
		}
	}
	c.h.svc.terrain = floor
	e := c.get(t, c.master)
	c.execSQL(t, `UPDATE combatants SET reaction_used = true, reaction_kind = 'opportunity', reaction_round = $2 WHERE id = $1`, c.id(t, "Toren"), e.GetRound())
	if _, err := c.adjustHP(t, e, "Ogro", damageHP(500)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	if got := c.who(t, c.master, "Toren"); got.GetCol() != 19 || !got.GetSqueezed() {
		t.Errorf("Toren on (%d, %d), squeezed %v; want column 19, squeezed", got.GetCol(), got.GetRow(), got.GetSqueezed())
	}
	if id := c.log(t, c.master, e).GetUndoableEventId(); id != "" {
		t.Errorf("the log offers %s to undo after the fall, want nothing", id)
	}
}

// A druid that takes a Large form beside a wall is whole before, squeezed after, and whole again when the form ends and
// when it is undone.
func TestSqueezeAFormThatGrowsAndEnds(t *testing.T) {
	t.Parallel()
	s := newShapersAt(t, 8)
	s.fight(t)
	s.execSQL(t, `UPDATE encounters SET grid_columns = 24, grid_rows = 16 WHERE id = $1`, s.get(t, s.master).GetId()) // the floor's own size
	s.h.svc.terrain = slices.DeleteFunc(openFloor(), func(sq grid.Square) bool { return sq == walkSq(13, 6) || sq == walkSq(13, 7) })
	if _, err := s.master.combat.MoveCombatant(t.Context(), connect.NewRequest(&playv1.MoveCombatantRequest{
		CampaignId: s.campaignID, EncounterId: s.get(t, s.master).GetId(), CombatantId: s.id(t, "Sálvia"), IdempotencyKey: newKey(), Col: 12, Row: 6, Forced: true,
	})); err != nil {
		t.Fatalf("move Sálvia error = %v", err)
	}
	squeezed := func() bool { return byLabel(t, s.get(t, s.master), "Sálvia").GetSqueezed() }
	grow := func() { s.mustAssume(t, s.bia, s.bri, "monster:brown-bear") }
	if squeezed() {
		t.Fatal("the druid is squeezed before the form")
	}
	w := newUndoWatch(t, s.armed)
	w.run(t, "a form that grows", nil, grow)
	if squeezed() {
		t.Error("squeezed after the undo of the form")
	}
	grow()
	if !squeezed() {
		t.Fatal("the bear beside the wall is not squeezed")
	}
	s.mustLeave(t, s.bia, s.bri)
	if squeezed() {
		t.Error("squeezed after the form ended")
	}
}

// unseeingFog is the real fog with one player who sees no square, as one who looks through a familiar far away.
type unseeingFog struct {
	FogSource
	user string
}

func (f unseeingFog) CombatSight(ctx context.Context, tx pgx.Tx, campaignID, mapID string) (maplink.CombatSight, error) {
	sight, err := f.FogSource.CombatSight(ctx, tx, campaignID, mapID)
	if err != nil || sight == nil {
		return sight, err
	}
	return unseeingSight{sight, f.user}, nil
}

type unseeingSight struct {
	maplink.CombatSight
	user string
}

func (s unseeingSight) Sees(userID string, sq grid.Square) bool {
	return userID != s.user && s.CombatSight.Sees(userID, sq)
}

// A trap's Dexterity save of a rider whose player does not see the squeezed mount tells that player nothing of the
// squeeze; the master reads it.
func TestSqueezeATrapSaveOfARiderWhoseMountIsNotSeen(t *testing.T) {
	t.Parallel()
	r, e, _ := darkTraps(t)
	statue := r.trap(t, "Estátua", 13, 8, func(s *mapsv1.TrapSpec) { s.Effect = luckyStatue(s.GetEffect().GetTargets()) })
	mount := r.id(t, "Goblin 1")
	r.execSQL(t, `UPDATE combatants SET size = 'large', grid_col = 9, grid_row = 7 WHERE id = $1`, mount)
	r.execSQL(t, `UPDATE combatants SET mounted_on_id = $1, grid_col = 9, grid_row = 7 WHERE id = $2`, mount, r.id(t, "Toren"))
	r.h.svc.terrain = slices.DeleteFunc(openFloor(), func(sq grid.Square) bool { return sq == walkSq(10, 7) || sq == walkSq(10, 8) })
	r.h.svc.SetFog(unseeingFog{r.h.svc.fog, r.caio.id})
	r.h.roller.queue(2, 3, 1, 1)
	if _, err := r.fireByHand(t, statue, r.id(t, "Toren")); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	read := func(u *user) string {
		return protojson.Format(r.get(t, u)) + protojson.Format(r.log(t, u, e))
	}
	if !strings.Contains(read(r.master), "Espremido") {
		t.Fatalf("the positive control failed: the master reads no Espremido: %s", read(r.master))
	}
	if got := read(r.caio); strings.Contains(got, "Espremido") {
		t.Errorf("the rider's player reads Espremido: %s", got)
	}
}
