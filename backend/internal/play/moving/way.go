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

// TakeOffBlocked says a player may not take off until the creature stands up: it may choose a way, is on the ground and
// must stand up first (MustStandUpFirst, which the jump reads too).
func (b Body) TakeOffBlocked(master bool) bool {
	return b.MayChoose() && !b.InTheAir() && b.MustStandUpFirst(master)
}
