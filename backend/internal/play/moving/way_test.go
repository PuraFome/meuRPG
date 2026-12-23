package moving

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

func TestTheWaysACreatureHas(t *testing.T) {
	t.Parallel()
	walk, fly := playv1.MoveMode_MOVE_MODE_WALK, playv1.MoveMode_MOVE_MODE_FLY
	for name, tc := range map[string]struct {
		body              Body
		walks, flies, two bool
	}{
		"both":       {Body{WalkFt: 30, FlyFt: 60}, true, true, true},
		"on foot":    {Body{WalkFt: 30}, true, false, false},
		"wings only": {Body{FlyFt: 30}, false, true, false},
		"hovers":     {Body{WalkFt: 50, FlyFt: 50, Hovers: true}, false, true, false},
	} {
		if got := [3]bool{tc.body.Allows(walk), tc.body.Allows(fly), tc.body.MayChoose()}; got != [3]bool{tc.walks, tc.flies, tc.two} {
			t.Errorf("%s: walk, fly, choice = %v", name, got)
		}
	}
}

func TestWhatIsLeftByAnyWay(t *testing.T) {
	t.Parallel()
	b := Body{WalkFt: 10, FlyFt: 80, UsedDFt: 100}
	if got := b.MostLeftAt(grid.SurfaceFloor); got != 700 {
		t.Errorf("MostLeftAt = %d, want 700", got)
	}
	b.Hovers = true
	if got := b.MostLeftAt(grid.SurfaceFloor); got != 0 {
		t.Errorf("hovering on the ground: MostLeftAt = %d, want 0", got)
	}
}

// The speed is the total the movement left is taken from.
func TestTheSpeedByAnyWay(t *testing.T) {
	t.Parallel()
	b := Body{WalkFt: 30, FlyFt: 50, UsedDFt: 100}
	for name, airborne := range map[string]bool{"on the ground": false, "in the air": true} {
		b.Airborne = airborne
		if got := b.MostSpeedAt(grid.SurfaceFloor); got != 500 {
			t.Errorf("%s: MostSpeedAt = %d, want 500", name, got)
		}
	}
	b.Airborne, b.Hovers = false, true
	if got := b.MostSpeedAt(grid.SurfaceFloor); got != 300 {
		t.Errorf("no choice: MostSpeedAt = %d, want 300, the way in force", got)
	}
}

func TestAJumpEndsOnTheGroundAndTakingOffProneIsBlocked(t *testing.T) {
	t.Parallel()
	flier := Body{WalkFt: 30, FlyFt: 30, Airborne: true}
	if flier.Jumping().InTheAir() {
		t.Error("a jump ends in the air")
	}
	if !(Body{FlyFt: 30, Airborne: true}).Jumping().InTheAir() {
		t.Error("a creature that cannot walk was put on the ground")
	}
	prone := Body{WalkFt: 30, FlyFt: 30, Prone: true}
	if !prone.TakeOffBlocked(true) || prone.TakeOffBlocked(false) || prone.In(playv1.MoveMode_MOVE_MODE_FLY).TakeOffBlocked(true) {
		t.Error("take off blocked: want only one that is held, on the ground")
	}
}

func TestAStepThatComesDownEntersTheSquareItLandsOn(t *testing.T) {
	t.Parallel()
	at := grid.Square{Col: 2, Row: 2}
	has := func(sq grid.Square) bool { return sq == at }
	landing := Step{From: &at, Path: PathOf(&at, at, true), Travels: true, Lands: &at}
	if !landing.Enters(has) || landing.SquaresIn(has) != 1 {
		t.Errorf("landing: enters %v, squares %d; want true and 1", landing.Enters(has), landing.SquaresIn(has))
	}
	landing.Lands = nil
	if landing.Enters(has) || landing.SquaresIn(has) != 0 {
		t.Error("a creature that did not move and did not come down entered the area")
	}
}
