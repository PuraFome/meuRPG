package moving

import (
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// SpendProblem says why a spend of movement by number is not a valid request, or "": a plain spend asks 1 to maxFt feet,
// a jump 1 to maxJumpDFt tenths of a foot, and only a long jump says where it lands.
func SpendProblem(req *playv1.SpendMovementRequest, maxFt, maxJumpDFt int32) string {
	jump := req.GetJump()
	switch {
	case req.GetLandingDifficult() && jump != playv1.JumpKind_JUMP_KIND_LONG:
		return "landing_difficult goes with a long jump only"
	case jump == playv1.JumpKind_JUMP_KIND_UNSPECIFIED:
		if ft := req.GetDistanceFt(); ft < 1 || ft > maxFt {
			return fmt.Sprintf("distance_ft must be 1 to %d", maxFt)
		}
	case jump != playv1.JumpKind_JUMP_KIND_LONG && jump != playv1.JumpKind_JUMP_KIND_HIGH:
		return "jump must be unset, LONG or HIGH"
	case req.GetJumpDft() < 1 || req.GetJumpDft() > maxJumpDFt:
		return fmt.Sprintf("jump_dft must be 1 to %d", maxJumpDFt)
	}
	return ""
}

// Spend is what a spend of movement by number takes from the turn, in tenths of a foot.
type Spend struct {
	// CostDFt is the movement it takes; DistanceDFt how far it goes along the ground and HeightDFt how high.
	CostDFt, DistanceDFt, HeightDFt int
	// LimitDFt is the limit of the jump, with the running start the request says; 0 for a plain spend.
	LimitDFt int
	// Crawls says the cost has the crawl in it.
	Crawls bool
}

// SpendOf works out a valid request. A jump takes its length or height (SRD 5.1, "Jumping"). No square prices the crawl here,
// so a creature that crawls pays two feet for each foot of a plain spend.
func (b Body) SpendOf(req *playv1.SpendMovementRequest) Spend {
	dft, running := int(req.GetJumpDft()), req.GetJumpRunningStart()
	switch req.GetJump() {
	case playv1.JumpKind_JUMP_KIND_LONG:
		return Spend{CostDFt: dft, DistanceDFt: dft, LimitDFt: b.LongJumpDFt(running)}
	case playv1.JumpKind_JUMP_KIND_HIGH:
		return Spend{CostDFt: dft, HeightDFt: dft, LimitDFt: b.HighJumpDFt(running)}
	}
	distance := int(req.GetDistanceFt()) * 10
	return Spend{CostDFt: distance * b.CrawlFactor(), DistanceDFt: distance, Crawls: b.Crawls()}
}
