package reach

import (
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// What a move of a combat reads over plain values: the squares it does not reach and why, the words of a line's
// extra and of a cover mark, and the running start a walk leaves.

// RunAfterWalk is the running start after a walk of length: consecutive moves on
// foot add up to it (10 ft just before); a flier's move is no run.
func RunAfterWalk(last, length int, flier bool) int {
	switch {
	case length == 0:
		return last
	case flier:
		return 0
	}
	return last + length
}

// SurfaceExtraOf is the word of a line's swim or climb extra.
func SurfaceExtraOf(s grid.Surface) playv1.SurfaceExtra {
	switch s {
	case grid.SurfaceWater:
		return playv1.SurfaceExtra_SURFACE_EXTRA_SWIM
	case grid.SurfaceClimb:
		return playv1.SurfaceExtra_SURFACE_EXTRA_CLIMB
	}
	return playv1.SurfaceExtra_SURFACE_EXTRA_UNSPECIFIED
}

// RefusedSquares lists the squares inside the circle of the movement left that are not
// reachable, and why not. They come in reading order too, like the reachable ones.
func RefusedSquares(t grid.Terrain, from grid.Square, left int, reachable map[grid.Square]bool, occ grid.OccupantMap, mover grid.Mover) []*playv1.RefusedSquare {
	var refused []*playv1.RefusedSquare
	radius := left/grid.DFtPerSquare + 1
	for row := max(from.Row-radius, 0); row <= min(from.Row+radius, t.Grid.Rows-1); row++ {
		for col := max(from.Col-radius, 0); col <= min(from.Col+radius, t.Grid.Columns-1); col++ {
			sq := grid.Square{Col: col, Row: row}
			if sq == from || reachable[sq] || grid.LengthDFt(from, sq) > left {
				continue
			}
			reason := moveRefusalOf(t.Move(from, sq, occ, mover), occ, sq)
			refused = append(refused, &playv1.RefusedSquare{Col: conv.Int32(col), Row: conv.Int32(row), Reason: reason})
		}
	}
	return refused
}

// moveRefusalOf is why a move to the square cannot be made: too costly unless something
// stops it, and then an enemy, an occupant or a wall.
func moveRefusalOf(mv grid.Move, occ grid.OccupantMap, sq grid.Square) playv1.MoveRefusal {
	switch {
	case mv.Blocked && mv.By == grid.StopOccupied:
		if _, here := occ.At(sq); here {
			return playv1.MoveRefusal_MOVE_REFUSAL_OCCUPIED
		}
		return playv1.MoveRefusal_MOVE_REFUSAL_ENEMY
	case mv.Blocked:
		return playv1.MoveRefusal_MOVE_REFUSAL_WALL
	}
	return playv1.MoveRefusal_MOVE_REFUSAL_TOO_COSTLY
}

// CoverMarkKey is a cover as the table stores the master's mark, and false for
// UNSPECIFIED (not a cover).
func CoverMarkKey(c playv1.CoverDegree) (string, bool) {
	switch c {
	case playv1.CoverDegree_COVER_DEGREE_NONE:
		return "none", true
	case playv1.CoverDegree_COVER_DEGREE_HALF:
		return "half", true
	case playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS:
		return "three_quarters", true
	case playv1.CoverDegree_COVER_DEGREE_TOTAL:
		return "total", true
	}
	return "", false
}
