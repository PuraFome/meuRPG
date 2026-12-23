package moving

import (
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// NoSuchWay is the refusal of a way the creature does not have.
const NoSuchWay = "the creature cannot move that way"

// MoveProblem is what no state of the combat could make right in a move's request, in the words of the refusal, or "": a jump
// that is not one, a jump in flight, a way that is none, and what only the master may ask (denied says it is that).
func MoveProblem(req *playv1.MoveCombatantRequest, master bool, maxHeightDFt int32) (why string, denied bool) {
	if why := jumpProblem(req, maxHeightDFt); why != "" {
		return why, false
	}
	if !Known(req.GetMode()) {
		return NoSuchWay, false
	}
	if why := mastersProblem(req); why != "" && !master {
		return why, true
	}
	jumps := req.GetJump() != playv1.JumpKind_JUMP_KIND_UNSPECIFIED
	if req.GetPlace() && jumps {
		return "a placement is not a jump", false
	}
	if req.GetLegendaryOption() != "" && (req.GetForced() || req.GetPlace() || jumps) {
		return "a legendary move is a walk: no jump, no forced move, no placement", false
	}
	return "", false
}

// jumpProblem is what is wrong with the jump asked for.
func jumpProblem(req *playv1.MoveCombatantRequest, maxHeightDFt int32) string {
	switch req.GetJump() {
	case playv1.JumpKind_JUMP_KIND_UNSPECIFIED:
		return ""
	case playv1.JumpKind_JUMP_KIND_LONG:
	case playv1.JumpKind_JUMP_KIND_HIGH:
		if h := req.GetJumpHeightDft(); h < 1 || h > maxHeightDFt {
			return fmt.Sprintf("jump_height_dft must be 1 to %d", maxHeightDFt)
		}
	default:
		return "jump must be a kind of jump"
	}
	if req.GetMode() == playv1.MoveMode_MOVE_MODE_FLY {
		return "a jump is not a flight"
	}
	return ""
}

// mastersProblem is the refusal, to anyone else, of what only the master asks: a forced move (a teleport, a token put right), a
// placement and a legendary move.
func mastersProblem(req *playv1.MoveCombatantRequest) string {
	switch {
	case req.GetForced():
		return "only the master may force a move"
	case req.GetPlace():
		return "only the master may place a combatant"
	case req.GetLegendaryOption() != "":
		return "only the master spends legendary actions"
	}
	return ""
}
