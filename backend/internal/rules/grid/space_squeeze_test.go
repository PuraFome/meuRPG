package grid_test

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func squeezer(size grid.Size) grid.Mover {
	m := bigMover(size)
	m.Squeezes = true
	return m
}

// corridor1 is a passage one square wide along row 1.
func corridor1() grid.Terrain { return open(7, "#######", ".......", "#######") }

func TestSqueezeThroughAPassageOneWide(t *testing.T) {
	t.Parallel()
	tr := corridor1()
	m := squeezer(grid.SizeLarge)
	mv := tr.Move(sq(0, 1), sq(5, 1), nil, m)
	// Each square costs 5 ft, and 5 ft more squeezed.
	if mv.Blocked || !mv.Squeezed || mv.CostDFt != 250+250 || len(mv.Entered) != 5 {
		t.Errorf("Move: %+v", mv)
	}
	got := tr.MoveUntil(sq(0, 1), sq(5, 1), nil, m, nil, 1000)
	if got.Reached != sq(5, 1) || got.CostDFt != 500 || !tr.SqueezedAt(got.Reached, nil, m) {
		t.Errorf("MoveUntil: %+v", got)
	}
	got = tr.MoveUntil(sq(0, 1), sq(5, 1), nil, m, nil, 299)
	if got.Reached != sq(2, 1) || got.CostDFt != 200 || got.Reason != grid.StopMovement {
		t.Errorf("out of movement: %+v", got)
	}
	tr.Difficult = grid.NewLayer(tr.Grid)
	tr.Difficult.Set(3, 1, true)
	if mv := tr.Move(sq(0, 1), sq(5, 1), nil, m); mv.CostDFt != 550 {
		t.Errorf("difficult adds up with squeezing: %+v", mv)
	}
}

func TestSqueezingIsOneSwitch(t *testing.T) {
	t.Parallel()
	tr := corridor1()
	if mv := tr.Move(sq(0, 1), sq(5, 1), nil, bigMover(grid.SizeLarge)); !mv.Blocked || mv.By != grid.StopWall {
		t.Errorf("without Squeezes: %+v", mv)
	}
	if tr.SqueezedAt(sq(2, 1), nil, bigMover(grid.SizeLarge)) {
		t.Error("a mover that does not squeeze is never squeezed")
	}
	if mv := tr.Jump(sq(0, 1), sq(5, 1), nil, squeezer(grid.SizeLarge)); !mv.Blocked {
		t.Errorf("a jump does not squeeze: %+v", mv)
	}
	if mv := tr.Move(sq(0, 1), sq(5, 1), nil, grid.Mover{Squeezes: true}); mv.Squeezed || mv.CostDFt != 250 {
		t.Errorf("one square is never squeezed: %+v", mv)
	}
}

func TestSqueezeThroughADoorOneWide(t *testing.T) {
	t.Parallel()
	tr := open(7, "...#...", ".......", "...#...")
	tr.Doors = grid.NewDoorLayer(tr.Grid)
	tr.Doors.Set(3, 1, grid.DoorClosed)
	m := squeezer(grid.SizeLarge)
	door := []grid.Square{sq(3, 1)}
	mv := tr.Move(sq(0, 0), sq(5, 0), nil, m)
	if mv.Blocked || mv.Squeezed || !slices.Equal(mv.Opens, door) {
		t.Errorf("Move: %+v", mv)
	}
	got := tr.MoveUntil(sq(0, 0), sq(5, 0), nil, m, nil, 1000)
	if got.Reached != sq(5, 0) || !slices.Equal(got.Opens, door) || got.CostDFt != mv.CostDFt || tr.SqueezedAt(got.Reached, nil, m) {
		t.Errorf("out again into a free space: %+v", got)
	}
	// Past the door, the free steps cost as they do for anybody.
	if out := tr.Move(sq(4, 0), sq(5, 0), nil, m); out.CostDFt != 50 || out.Squeezed {
		t.Errorf("in the open: %+v", out)
	}
}

func TestSqueezeDoesNotSlipBetweenCorners(t *testing.T) {
	t.Parallel()
	tr := open(4, "..##", "..##", "##..", "##..")
	m := squeezer(grid.SizeLarge)
	if mv := tr.Move(sq(0, 0), sq(1, 1), nil, m); mv.Blocked || !mv.Squeezed {
		t.Errorf("up to the corner: %+v", mv)
	}
	if mv := tr.Move(sq(0, 0), sq(2, 2), nil, m); !mv.Blocked || mv.By != grid.StopWall {
		t.Errorf("through the corner: %+v", mv)
	}
	got := tr.MoveUntil(sq(0, 0), sq(2, 2), nil, m, nil, 1000)
	if got.Reached != sq(1, 1) || got.Reason != grid.StopWall {
		t.Errorf("MoveUntil stops at the corner: %+v", got)
	}
}

func TestHugeSqueezesThroughTwoWideOnly(t *testing.T) {
	t.Parallel()
	m := squeezer(grid.SizeHuge)
	two := open(6, "######", "......", "......", "######")
	if mv := two.Move(sq(0, 1), sq(3, 1), nil, m); mv.Blocked || !mv.Squeezed || mv.CostDFt != 300 {
		t.Errorf("two wide: %+v", mv)
	}
	one := open(8, "...#....", "........", "...#....", "...#....")
	if mv := one.Move(sq(0, 0), sq(5, 0), nil, m); !mv.Blocked || mv.By != grid.StopWall {
		t.Errorf("one wide: %+v", mv)
	}
}

func TestSqueezePastACreature(t *testing.T) {
	t.Parallel()
	tr := blank(8, 2)
	m := squeezer(grid.SizeLarge)
	foe := grid.OccupantMap{sq(3, 0): {Size: grid.SizeMedium, Hostile: true}}
	if mv := tr.Move(sq(0, 0), sq(5, 0), foe, bigMover(grid.SizeLarge)); !mv.Blocked || mv.By != grid.StopOccupied {
		t.Errorf("without Squeezes: %+v", mv)
	}
	mv := tr.Move(sq(0, 0), sq(5, 0), foe, m)
	// The squares it does not use neither block nor cost: only squeezing does.
	// Two of its five steps are squeezed ones.
	if mv.Blocked || mv.Squeezed || mv.CostDFt != 250+100 {
		t.Errorf("past a hostile creature: %+v", mv)
	}
	ally := grid.OccupantMap{sq(3, 1): {Size: grid.SizeMedium}}
	mv = tr.Move(sq(0, 0), sq(2, 0), ally, m)
	if mv.Blocked || !mv.Squeezed || mv.CostDFt != 100+50 {
		t.Errorf("ending beside an ally: %+v", mv)
	}
	got := tr.MoveUntil(sq(0, 0), sq(2, 0), ally, m, nil, 1000)
	if got.Reached != sq(2, 0) || got.CostDFt != mv.CostDFt || !tr.SqueezedAt(got.Reached, ally, m) {
		t.Errorf("MoveUntil: %+v", got)
	}
}

// With more than one block to squeeze into, the mover keeps off a shut door
// and off difficult terrain.
func TestSqueezeTakesTheCheapestBlock(t *testing.T) {
	t.Parallel()
	tr := open(5, ".....", "...#.")
	tr.Doors = grid.NewDoorLayer(tr.Grid)
	tr.Doors.Set(3, 0, grid.DoorClosed)
	m := squeezer(grid.SizeLarge)
	if mv := tr.Move(sq(1, 0), sq(2, 0), nil, m); mv.Blocked || len(mv.Opens) != 0 || mv.CostDFt != 100 {
		t.Errorf("a door beside the way: %+v", mv)
	}
	tr.Doors = nil
	tr.Difficult = grid.NewLayer(tr.Grid)
	tr.Difficult.Set(3, 0, true)
	if mv := tr.Move(sq(1, 0), sq(2, 0), nil, m); mv.Blocked || mv.CostDFt != 100 {
		t.Errorf("rubble beside the way: %+v", mv)
	}
}

func TestSqueezedStartWalksOut(t *testing.T) {
	t.Parallel()
	tr := open(7, "###....", ".......", ".......")
	m := squeezer(grid.SizeLarge)
	mv := tr.Move(sq(0, 0), sq(3, 0), nil, m)
	if mv.Blocked || mv.Squeezed {
		t.Errorf("from a wall into the open: %+v", mv)
	}
	if got := tr.MoveUntil(sq(0, 0), sq(0, 0), nil, m, nil, 1000); got.Reached != sq(0, 0) || !tr.SqueezedAt(got.Reached, nil, m) {
		t.Errorf("staying: %+v", got)
	}
	if mv := tr.Move(sq(0, 0), sq(0, 0), nil, m); !mv.Squeezed {
		t.Errorf("staying, Move: %+v", mv)
	}
}

func TestRoomFor(t *testing.T) {
	t.Parallel()
	tr := open(5, "..#..", ".....", ".....")
	tr.Doors = grid.NewDoorLayer(tr.Grid)
	tr.Doors.Set(4, 2, grid.DoorClosed)
	occ := grid.OccupantMap{sq(0, 2): {Size: grid.SizeMedium}, sq(3, 2): {Size: grid.SizeTiny}}
	large, tiny := bigMover(grid.SizeLarge), grid.Mover{Size: grid.SizeTiny}
	cases := []struct {
		name string
		s    grid.Space
		m    grid.Mover
		room grid.Room
		by   grid.StopReason
	}{
		{"open floor", grid.Space{At: sq(0, 0), Side: 2}, large, grid.RoomFree, grid.StopNone},
		{"a wall", grid.Space{At: sq(1, 0), Side: 2}, large, grid.RoomSqueezed, grid.StopWall},
		{"over the edge", grid.Space{At: sq(4, 0), Side: 2}, large, grid.RoomSqueezed, grid.StopWall},
		{"off the grid", grid.Space{At: sq(5, 0), Side: 2}, large, grid.RoomNone, grid.StopWall},
		{"a creature", grid.Space{At: sq(0, 1), Side: 2}, large, grid.RoomSqueezed, grid.StopOccupied},
		{"a shut door", grid.Space{At: sq(4, 2)}, grid.Mover{}, grid.RoomNone, grid.StopWall},
		{"one square on a creature", grid.Space{At: sq(0, 2)}, grid.Mover{}, grid.RoomNone, grid.StopOccupied},
		{"Tiny with Tiny", grid.Space{At: sq(3, 2)}, tiny, grid.RoomFree, grid.StopNone},
		{"Tiny with Medium", grid.Space{At: sq(0, 2)}, tiny, grid.RoomNone, grid.StopOccupied},
	}
	for _, c := range cases {
		if room, by := tr.RoomFor(c.s, occ, c.m); room != c.room || by != c.by {
			t.Errorf("%s: room %d %q, want %d %q", c.name, room, by, c.room, c.by)
		}
	}
}

// The speed, the cost and the surface of a big mover's MoveUntil are those of
// the squares most of its space is on, not of its stored square.
func TestBigMoverUntilCostsAndSpeeds(t *testing.T) {
	t.Parallel()
	tr := blank(6, 2)
	tr.Surface = grid.NewSurfaceLayer(tr.Grid)
	for _, s := range []grid.Square{sq(2, 1), sq(3, 0), sq(3, 1)} {
		tr.Surface.Set(s.Col, s.Row, grid.SurfaceWater)
	}
	m := bigMover(grid.SizeLarge)
	got := tr.MoveUntil(sq(0, 0), sq(2, 0), nil, m, nil, 1000)
	if got.Reached != sq(2, 0) || got.CostDFt != 150 || got.Reason != grid.StopNone {
		t.Errorf("%+v, want 50 of swimming", got)
	}
	m.Speeds = &grid.Speeds{FloorDFt: 300, WaterDFt: 100}
	got = tr.MoveUntil(sq(0, 0), sq(2, 0), nil, m, nil, 1000)
	if got.Reached != sq(1, 0) || got.CostDFt != 50 || got.Reason != grid.StopMovement {
		t.Errorf("%+v, want stopped at the water speed", got)
	}
}

// Every block reached stays open to the next step, the dearer ones too; a step
// that goes on from a dearer block pays for it then.
func TestSqueezeKeepsTheDearerBlocks(t *testing.T) {
	t.Parallel()
	tr := open(3, "...", "..#", "...")
	tr.Difficult = grid.NewLayer(tr.Grid)
	tr.Difficult.Set(1, 1, true)
	// 141 of line, 50 for each of the two squeezed steps and 50 for the difficult square.
	if mv := tr.Move(sq(0, 2), sq(2, 0), nil, squeezer(grid.SizeLarge)); mv.Blocked || mv.CostDFt != 291 {
		t.Errorf("%+v", mv)
	}
}

func TestSqueezedStartStandsOnFreeBlocksOnly(t *testing.T) {
	t.Parallel()
	tr := corridor1()
	m := squeezer(grid.SizeLarge)
	foe := grid.OccupantMap{sq(3, 1): {Size: grid.SizeMedium, Hostile: true}}
	if mv := tr.Move(sq(0, 1), sq(2, 1), foe, m); mv.Blocked {
		t.Fatalf("up to the creature: %+v", mv)
	}
	if mv := tr.Move(sq(2, 1), sq(5, 1), foe, m); !mv.Blocked || mv.By != grid.StopOccupied {
		t.Errorf("on past it: %+v", mv)
	}
}

// A mover with no free block at its start is not kept in by who stands there.
func TestSqueezerWithNoFreeBlockWalksOut(t *testing.T) {
	t.Parallel()
	m := squeezer(grid.SizeLarge)
	walled := open(5, "##...", "##...")
	if mv := walled.Move(sq(0, 0), sq(2, 0), nil, m); mv.Blocked {
		t.Errorf("out of a wall: %+v", mv)
	}
	all := grid.OccupantMap{}
	for _, s := range (grid.Space{Side: 2}).Squares() {
		all[s] = grid.Occupant{Size: grid.SizeMedium, Hostile: true}
	}
	if mv := blank(5, 2).Move(sq(0, 0), sq(2, 0), all, m); mv.Blocked || mv.Squeezed || mv.CostDFt != 100 {
		t.Errorf("from under creatures: %+v", mv)
	}
}

func TestRefusedSqueezerReadsWhatStoppedItsBlock(t *testing.T) {
	t.Parallel()
	m := squeezer(grid.SizeLarge)
	foe := grid.OccupantMap{sq(3, 1): {Size: grid.SizeMedium, Hostile: true}}
	door := corridor1()
	door.Doors = grid.NewDoorLayer(door.Grid)
	door.Doors.Set(3, 1, grid.DoorLocked)
	for _, row := range []int{0, 1} {
		got := door.MoveUntil(sq(0, row), sq(5, row), foe, m, nil, 1000)
		if got.Reason != grid.StopLocked || got.LockedAt != sq(3, 1) || got.Reached != sq(2, row) {
			t.Errorf("row %d, locked door: %+v", row, got)
		}
		got = corridor1().MoveUntil(sq(0, row), sq(5, row), foe, m, nil, 1000)
		if got.Reason != grid.StopOccupied || got.Reached != sq(2, row) {
			t.Errorf("row %d, creature: %+v", row, got)
		}
	}
}

func TestMoveUntilStopsAtASqueezedEnd(t *testing.T) {
	t.Parallel()
	tr := blank(8, 2)
	m := squeezer(grid.SizeLarge)
	ally := grid.OccupantMap{sq(3, 1): {Size: grid.SizeMedium}}
	got := tr.MoveUntil(sq(0, 0), sq(5, 0), ally, m, nil, 150)
	if got.Reached != sq(2, 0) || got.CostDFt != 150 || !tr.SqueezedAt(got.Reached, ally, m) {
		t.Errorf("%+v", got)
	}
}

func TestStayingSqueezedAgreesWithSqueezedAt(t *testing.T) {
	t.Parallel()
	tr := blank(4, 2)
	m := squeezer(grid.SizeLarge)
	ally := grid.OccupantMap{sq(1, 1): {Size: grid.SizeMedium}}
	mv := tr.Move(sq(0, 0), sq(0, 0), ally, m)
	if !mv.Squeezed || !tr.SqueezedAt(sq(0, 0), ally, m) {
		t.Errorf("%+v", mv)
	}
}

// A mover that starts squeezed has stood on the free blocks of its space: it does not pay for them again.
func TestSqueezedStartDoesNotPayForItsOwnBlocks(t *testing.T) {
	t.Parallel()
	m := bigMover(grid.SizeLarge)
	m.Squeezes = true
	ally := grid.OccupantMap{sq(1, 0): {Size: grid.SizeMedium}}
	if mv := blank(5, 2).Move(sq(0, 0), sq(2, 0), ally, m); mv.Blocked || mv.CostDFt != 150 {
		t.Errorf("Move() = %+v, want cost 150", mv)
	}
}

// Ending squeezed on a step is offered only when the movement pays for it.
func TestSqueezedStopNeedsTheMovement(t *testing.T) {
	t.Parallel()
	m := bigMover(grid.SizeLarge)
	m.Squeezes = true
	ally := grid.OccupantMap{sq(2, 1): {Size: grid.SizeMedium}}
	if got := blank(8, 2).MoveUntil(sq(0, 0), sq(5, 0), ally, m, nil, 150); got.Reached != sq(1, 0) || got.CostDFt != 100 {
		t.Errorf("MoveUntil() reached %v for %d, want (1, 0) for 100", got.Reached, got.CostDFt)
	}
}
