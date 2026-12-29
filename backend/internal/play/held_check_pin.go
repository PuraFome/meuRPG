package play

import (
	"context"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/checkpin"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// A check that waits for a question (Lucky, a Bardic Inspiration die) keeps the circumstances it was asked with: the
// scene's check, the group check (the player's own and the master's for a player) and the puzzle's hint. The request the
// hold keeps carries them (CheckPin, its field check_pin), and the answer, which runs the request again, settles with them.

const checkPinField protoreflect.Name = "check_pin"

// askedCheck is that step, over the circumstances as they are now: it gives the mode to roll with and the request to
// keep. A run that answers a held roll takes the circumstances of the kept request; any other run keeps the ones of now,
// whatever the request sent said.
func askedCheck[R proto.Message](ctx context.Context, req R, cm checkMode) (checkMode, R) {
	kept, _ := proto.Clone(req).(R)
	m := kept.ProtoReflect()
	field := m.Descriptor().Fields().ByName(checkPinField)
	if _, answering := heldReplyOf(ctx); answering && m.Has(field) {
		pin, _ := m.Get(field).Message().Interface().(*playv1.CheckPin)
		return cm.pinnedTo(pin), kept
	}
	m.Set(field, protoreflect.ValueOfMessage(cm.pin().ProtoReflect()))
	return cm, kept
}

// askedOfGroup is askedCheck for the member of a group check being rolled; a roll with no request to keep is left as
// it is.
func askedOfGroup(ctx context.Context, cm checkMode) checkMode {
	if gh := groupHoldOf(ctx); gh != nil {
		cm, gh.raw = askedCheck(ctx, gh.raw, cm)
	}
	return cm
}

// withoutCheckPin is the request as the caller sent it, which is what a retry of its key is told apart by.
func withoutCheckPin[R proto.Message](req R) R {
	bare, _ := proto.Clone(req).(R)
	m := bare.ProtoReflect()
	m.Clear(m.Descriptor().Fields().ByName(checkPinField))
	return bare
}

// pin is the circumstances of the check, to keep.
func (cm checkMode) pin() *playv1.CheckPin { return checkpin.Of(cm.Sources, cm.hide, cm.Helps) }

// pinnedTo is the check with the circumstances kept in place of the ones of now.
func (cm checkMode) pinnedTo(pin *playv1.CheckPin) checkMode {
	sources, hidden := checkpin.Sources(pin, cm.Sources)
	cm.Sources, cm.Mode, cm.Helps = sources, combat.Resolve(sources), pin.GetHelpIds()
	cm.hide = alsoHidden(cm.hide, hidden)
	return cm
}
