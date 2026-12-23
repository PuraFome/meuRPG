package heldmsg

import (
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// extraDice is the field of a check's request that holds the faces of the dice the effects add.
const extraDice = "extra_die_faces"

// PinExtra keeps in the request the faces of the dice the effects added to the roll, so that the answer settles on the dice the
// question was asked with. A roll with no such die leaves the request as it is.
func PinExtra(req proto.Message, faces []int32) {
	m := req.ProtoReflect()
	f := m.Descriptor().Fields().ByName(extraDice)
	if f == nil || len(faces) == 0 {
		return
	}
	m.Clear(f)
	list := m.Mutable(f).List()
	for _, face := range faces {
		list.Append(protoreflect.ValueOfInt32(face))
	}
}

// HashForm is the request as its idempotency hash reads it. With the app's dice the faces of the effects' dice are not the
// caller's to send, so the request and the one the hold pinned them in (PinExtra) hash the same.
func HashForm(req proto.Message, inApp bool) proto.Message {
	f := req.ProtoReflect().Descriptor().Fields().ByName(extraDice)
	if !inApp || f == nil {
		return req
	}
	out := proto.Clone(req)
	out.ProtoReflect().Clear(f)
	return out
}

// Fitting is the dice an answer counts and their faces, from the faces kept with the question, in the same order: a die takes
// the face in its place when it has that many sides. A die with no such face is left out (an effect that began while the
// question waited), and so is a face with no die (one that ended).
func Fitting[D any](dice []D, sides func(D) int, kept []int32) ([]D, []int32) {
	var out []D
	var faces []int32
	for i, d := range dice {
		if i < len(kept) && kept[i] >= 1 && int(kept[i]) <= sides(d) {
			out, faces = append(out, d), append(faces, kept[i])
		}
	}
	return out, faces
}
