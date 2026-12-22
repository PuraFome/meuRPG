// Package heldrequest reads and pins the request a held action keeps (RN-31), over the request's own values.
package heldrequest

import (
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// SameApartFromPins says two attack requests are the same but for what the gate pins in a held one.
func SameApartFromPins(a, b *playv1.RollAttackRequest) bool {
	unpin := func(r *playv1.RollAttackRequest) *playv1.RollAttackRequest {
		c, _ := proto.Clone(r).(*playv1.RollAttackRequest)
		c.RollMode, c.ModeReason, c.D20Faces, c.PowerAttackPin = 0, "", nil, nil
		return c
	}
	return proto.Equal(unpin(a), unpin(b))
}

// PinFaces keeps both d20 of a weapon attack rolled with advantage or disadvantage in the request, so that the answer settles this
// roll and not another. A request of another kind is left as it is.
func PinFaces(req proto.Message, faces []int32) {
	r, ok := req.(*playv1.RollAttackRequest)
	if !ok {
		return
	}
	sent := len(r.D20Faces) > 0 // a die typed as a list of one is kept as such: the answer asks for the roll again
	r.D20Faces = nil
	if len(faces) > 1 || sent {
		r.D20Faces = faces
	}
}
