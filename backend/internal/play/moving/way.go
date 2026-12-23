package moving

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The way of a move (SRD 5.1, "Using Different Speeds"): a creature that walks and flies chooses it for each part of its
// move, and what was moved comes off each speed.

// Allows says the creature may move that way: it flies only with a fly speed, and walks only with a walking speed and no
// hovering flight. No way said is always allowed.
func (b Body) Allows(mode playv1.MoveMode) bool {
	switch mode {
	case playv1.MoveMode_MOVE_MODE_FLY:
		return b.FlyFt > 0
	case playv1.MoveMode_MOVE_MODE_WALK:
		return b.WalkFt > 0 && (!b.Hovers || b.FlyFt <= 0)
	}
	return true
}

// In is the creature moving that way; with none said, as it stands now.
func (b Body) In(mode playv1.MoveMode) Body {
	switch mode {
	case playv1.MoveMode_MOVE_MODE_FLY:
		b.Airborne = true
	case playv1.MoveMode_MOVE_MODE_WALK:
		b.Airborne = false
	}
	return b
}

// Mode is the way the creature moves as it stands.
func (b Body) Mode() playv1.MoveMode {
	if b.InTheAir() {
		return playv1.MoveMode_MOVE_MODE_FLY
	}
	return playv1.MoveMode_MOVE_MODE_WALK
}

// Known says the value is a way of a move, or none said.
func Known(mode playv1.MoveMode) bool {
	_, ok := playv1.MoveMode_name[int32(mode)]
	return ok
}

// FreshMostDFt is the most the creature could move from the start of a turn (nothing spent, no Dash), on any surface and by
// any way it may choose, in tenths of a foot.
func (b Body) FreshMostDFt() int {
	b.UsedDFt, b.Dashed = 0, false
	most := MostLeftDFt(b.Speeds())
	if !b.MayChoose() {
		return most
	}
	return max(MostLeftDFt(b.In(playv1.MoveMode_MOVE_MODE_WALK).Speeds()), MostLeftDFt(b.In(playv1.MoveMode_MOVE_MODE_FLY).Speeds()))
}

// Jumping is the creature in a jump, which starts and ends on the ground and is paid by the walking speed. One that cannot
// walk, or hovers, stays where it is.
func (b Body) Jumping() Body {
	if b.Allows(playv1.MoveMode_MOVE_MODE_WALK) {
		b.Airborne = false
	}
	return b
}

// MostLeftAt is the most the creature has left on a surface by any way it may choose, in tenths of a foot.
func (b Body) MostLeftAt(sf grid.Surface) int {
	left := b.Speeds().LeftAt(sf)
	if !b.MayChoose() {
		return left
	}
	return max(b.In(playv1.MoveMode_MOVE_MODE_WALK).Speeds().LeftAt(sf), b.In(playv1.MoveMode_MOVE_MODE_FLY).Speeds().LeftAt(sf))
}

// MostSpeedAt is the speed on a surface that MostLeftAt is taken from, in tenths of a foot: the most of the speeds the
// creature may choose, and the speed of the way in force where it may not choose.
func (b Body) MostSpeedAt(sf grid.Surface) int {
	if !b.MayChoose() {
		return b.Speeds().Limit(sf)
	}
	return max(b.In(playv1.MoveMode_MOVE_MODE_WALK).Speeds().Limit(sf), b.In(playv1.MoveMode_MOVE_MODE_FLY).Speeds().Limit(sf))
}

// TakeOffBlocked says whoever is held until the creature stands up (MustStandUpFirst, which the jump reads too) may not
// take it off: it may choose a way and is on the ground.
func (b Body) TakeOffBlocked(held bool) bool {
	return held && b.MayChoose() && !b.InTheAir()
}

// SayWays fills what the options say of the ways: the one they are for (asked), whether the creature has a choice, what
// is left to move each way it has and whether whoever is held until it stands up may not take it off.
func (b Body) SayWays(out *playv1.GetMoveOptionsResponse, asked playv1.MoveMode, held bool, left func(playv1.MoveMode) int32) {
	leftIn := func(mode playv1.MoveMode) int32 {
		if !b.Allows(mode) {
			return 0
		}
		return left(mode)
	}
	out.Mode, out.ModeChoice = asked, b.MayChoose()
	out.WalkLeftDft, out.FlyLeftDft = leftIn(playv1.MoveMode_MOVE_MODE_WALK), leftIn(playv1.MoveMode_MOVE_MODE_FLY)
	out.TakeOffBlocked = b.TakeOffBlocked(held)
}
