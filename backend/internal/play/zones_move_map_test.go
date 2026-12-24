package play

import (
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The move of an area reads the map the caller knows (#1636): the picked square is refused only where it is off the map
// or drawn to them as a wall, a secret door included. The master, and the master acting for the caster, read the real
// map. These tests need the database. The beam starts at (10,7); (16,7) is past the torch of Toren at (5,7).

// beamByTheMap casts the Moonbeam at (10,7) on the cave with a painted map and waits for Toren's next turn.
func beamByTheMap(t *testing.T, fog bool) (*fogCave, *playv1.SpellZone) {
	t.Helper()
	f := newFogCaveWith(t, druidCave(t))
	if fog {
		f.groupVision(t, false)
	} else {
		f.execSQL(t, `UPDATE maps SET fog_enabled = false WHERE id = $1`, f.mapID)
	}
	f.zoneFight(t)
	f.mustCastArea(t, f.caio, "Toren", moonbeamKey, slotOfLevel(2), at(10, 7), nil)
	z := f.oneZone(t, f.master, moonbeamKey)
	f.nextTurnOf(t, "Toren")
	return f, z
}

func (f *fogCave) paintWall(t *testing.T, col, row int32) {
	t.Helper()
	f.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 1, &mapsv1.MapSquare{Col: col, Row: row})
}

func (f *fogCave) paintSecretDoor(t *testing.T, col, row int32) {
	t.Helper()
	f.paint(t, doorLayer, int32(mapsv1.DoorState_DOOR_STATE_SECRET), &mapsv1.MapSquare{Col: col, Row: row})
}

func TestTheMoveReadsTheMapTheCallerKnows(t *testing.T) {
	t.Parallel()
	f, z := beamByTheMap(t, true)
	open, err := f.previewMove(t, f.caio, z.GetId(), 16, 7, false)
	if err != nil {
		t.Fatalf("PreviewSpellZoneMove() error = %v", err)
	}
	f.paintWall(t, 16, 7)
	if f.seesSquare(t, f.caio, 16, 7) {
		t.Fatal("Toren's player sees the wall, so the test proves nothing")
	}
	got, err := f.previewMove(t, f.caio, z.GetId(), 16, 7, false)
	if err != nil {
		t.Fatalf("PreviewSpellZoneMove() of a square with a wall the player does not know: %v", err)
	}
	if !proto.Equal(got, open) {
		t.Errorf("preview = %v, want the open floor's %v", got, open)
	}
	_, err = f.moveBeam(t, f.master, z.GetId(), 16, 7, byCaster())
	wantCode(t, "the master acting for the caster", err, connect.CodeInvalidArgument)
	f.wantBeamAt(t, 10, false)
	f.mustMoveBeam(t, f.caio, z.GetId(), 16, 7)
	f.wantBeamAt(t, 15, true)
}

func TestTheMoveRefusesAWallTheCallerKnows(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		fog, door bool
		col       int32
	}{
		"a wall in sight":          {fog: true, col: 9},
		"a secret door in sight":   {fog: true, door: true, col: 9},
		"a wall without fog":       {col: 16},
		"a near wall without fog":  {col: 9},
		"a secret door without it": {door: true, col: 9},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, z := beamByTheMap(t, tt.fog)
			if tt.door {
				f.paintSecretDoor(t, tt.col, 7)
			} else {
				f.paintWall(t, tt.col, 7)
			}
			_, moved := f.moveBeam(t, f.caio, z.GetId(), tt.col, 7)
			_, previewed := f.previewMove(t, f.caio, z.GetId(), tt.col, 7, false)
			wantCode(t, "the move", moved, connect.CodeInvalidArgument)
			wantCode(t, "the preview", previewed, connect.CodeInvalidArgument)
			if moved != nil && previewed != nil && moved.Error() != previewed.Error() {
				t.Errorf("the preview refuses with %q, the move with %q", previewed, moved)
			}
			f.wantBeamAt(t, 10, false)
		})
	}
}
