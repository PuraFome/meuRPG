package heldmsg

import (
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Answered is the response of the path that was run again, in the arm of the oneof it belongs to, with the
// next question of the same roll copied out of it.
func Answered(out proto.Message) *playv1.AnswerHeldRollResponse {
	res := &playv1.AnswerHeldRollResponse{}
	switch o := out.(type) {
	case *playv1.RollAttackResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_Attack{Attack: o}, o.GetHeldRollOffer()
	case *playv1.CastSpellResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_SpellCast{SpellCast: o}, o.GetHeldRollOffer()
	case *playv1.RollEffectSaveResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_EffectSave{EffectSave: o}, o.GetHeldRollOffer()
	case *playv1.ResolveConcentrationSaveResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_ConcentrationSave{ConcentrationSave: o}, o.GetHeldRollOffer()
	case *playv1.RollSceneCheckResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_SceneCheck{SceneCheck: o}, o.GetHeldRollOffer()
	case *playv1.RollGroupCheckResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_GroupCheck{GroupCheck: o}, o.GetHeldRollOffer()
	case *playv1.RollForPlayerResponse: // the master's roll for a player is a group check's, in the same arm
		g := &playv1.RollGroupCheckResponse{GroupCheck: o.GetGroupCheck(), InspirationOffer: o.GetInspirationOffer(), LuckyOffer: o.GetLuckyOffer(), HeldRollOffer: o.GetHeldRollOffer()}
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_GroupCheck{GroupCheck: g}, g.GetHeldRollOffer()
	default:
		answeredCheck(out, res)
	}
	return res
}

// answeredCheck fills res for the checks outside the attack and save family: either side of a contest, Hide,
// the Counterspell check, a death save, an initiative, a trap search and a puzzle hint.
func answeredCheck(out proto.Message, res *playv1.AnswerHeldRollResponse) {
	switch o := out.(type) {
	case *playv1.StartContestResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_Contest{Contest: o}, o.GetHeldRollOffer()
	case *playv1.RespondContestResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_ContestAnswer{ContestAnswer: o}, o.GetHeldRollOffer()
	case *playv1.HideResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_Hide{Hide: o}, o.GetHeldRollOffer()
	case *playv1.AnswerReactionResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_CounterspellCheck{CounterspellCheck: o}, o.GetHeldRollOffer()
	case *playv1.RollDeathSaveResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_DeathSave{DeathSave: o}, o.GetHeldRollOffer()
	case *playv1.SubmitInitiativeResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_Initiative{Initiative: o}, o.GetHeldRollOffer()
	case *playv1.SearchForTrapsResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_TrapSearch{TrapSearch: o}, o.GetHeldRollOffer()
	case *playv1.TryPuzzleHintResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_HintTry{HintTry: o}, o.GetHeldRollOffer()
	case *playv1.RollMountSaveResponse:
		res.Result, res.Next = &playv1.AnswerHeldRollResponse_MountSave{MountSave: o}, o.GetHeldRollOffer()
	}
}
