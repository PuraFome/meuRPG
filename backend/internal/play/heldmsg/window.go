package heldmsg

import (
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// ForgetsOn says whether the question kept for a reaction window goes when the window closes with the status, and whether the status
// was decided at all. Whatever closed the window, nothing is left for the question to settle. A roll that answered its window answered
// its question first, and an answered question is not touched. An answer with no roll (keeping the concentration, skipping the save,
// not using the reaction, leaving the roll to the master) closes the window with the question open: it is forgotten and refunded.
func ForgetsOn(status string) (forget, decided bool) {
	switch status {
	case "answered", "closed":
		return true, true
	}
	return false, false
}

// Window is what a closing reaction window is asked by: its id, its kind, its reactor and the contest it waits for ("" when it waits
// for none).
type Window struct{ ID, Kind, Reactor, Contest string }

// Names says the request a held roll of the kind keeps answers the window: a saving throw or a Counterspell by the window's id, an
// attack by the window its throw answers, a defender's answer by the contest, and a rider's save by the rider, whose request names
// no window. A request that does not read names none. Ids compare in any case, as the server takes them.
func Names(kind string, request []byte, w Window) bool {
	switch kind {
	case "concentration_save":
		return strings.EqualFold(windowOf(request, &playv1.ResolveConcentrationSaveRequest{}), w.ID)
	case "effect_save":
		return strings.EqualFold(windowOf(request, &playv1.RollEffectSaveRequest{}), w.ID)
	case "counterspell_check":
		return strings.EqualFold(windowOf(request, &playv1.AnswerReactionRequest{}), w.ID)
	case "weapon_attack":
		var req playv1.RollAttackRequest
		return proto.Unmarshal(request, &req) == nil && strings.EqualFold(req.GetCatchWindowId(), w.ID)
	case "contest_check":
		return w.Contest != "" && strings.EqualFold(defendedContest(request), w.Contest)
	case "mount_save":
		var req playv1.RollMountSaveRequest
		return w.Kind == "mount_save" && proto.Unmarshal(request, &req) == nil && strings.EqualFold(req.GetRiderId(), w.Reactor)
	}
	return false
}

// windowOf is the window the request names, read into req, the empty message of its type.
func windowOf(request []byte, req interface {
	proto.Message
	GetWindowId() string
},
) string {
	if proto.Unmarshal(request, req) != nil {
		return ""
	}
	return req.GetWindowId()
}

// defendedContest is the contest a defender's kept request answers: a held contest keeps its request as an Any, since the
// initiator's roll waits as the same kind.
func defendedContest(request []byte) string {
	var kept anypb.Any
	if proto.Unmarshal(request, &kept) != nil {
		return ""
	}
	req, err := kept.UnmarshalNew()
	if err != nil {
		return ""
	}
	respond, ok := req.(*playv1.RespondContestRequest)
	if !ok {
		return ""
	}
	return respond.GetContestId()
}
