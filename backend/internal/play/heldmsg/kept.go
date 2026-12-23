package heldmsg

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
)

// KeptDie is one die that an effect or a maneuver added to a roll that waits: who gave it and the face it showed.
type KeptDie struct {
	EffectID         string
	CharacterID      string
	ManeuverResource string
	Key              string
	Faces            int
	Sign             int
	Face             int32
}

// giver is who gave the die, without the face it showed.
func (d KeptDie) giver() KeptDie {
	d.Face = 0
	return d
}

// keptMark ends the record of the kept dice, after its length.
const keptMark = "\x00meurpg.kept-dice\x00"

// keepsDice says a held roll of the kind keeps the dice that effects added to it.
func keepsDice(kind string) bool {
	switch kind {
	case "scene_check", "group_check", "trap_search", "hint_try":
		return true
	}
	return false
}

// Join is what the row of a held roll holds: the request as it was sent and, for a kind that keeps dice, one record after it
// (the dice as JSON, their length and a mark), written when there are none too, so that bytes a caller sent are never read as
// a record. The record is not a field of the request: the request is what the caller sends and what its idempotency hash reads,
// so a kept die in it would be one a caller could send.
func Join(kind string, body []byte, dice []KeptDie) []byte {
	if !keepsDice(kind) {
		return body
	}
	record, _ := json.Marshal(append([]KeptDie{}, dice...)) // "[]" with no die; strings and integers only
	out := append(bytes.Clone(body), record...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(record))) //nolint:gosec // a few dice
	return append(out, keptMark...)
}

// Split is the request and the kept dice of the row of a held roll. A row with no record is the request alone, unchanged,
// and its dice are nil; a record of no die gives an empty list.
func Split(kind string, row []byte) ([]byte, []KeptDie) {
	rest, found := bytes.CutSuffix(row, []byte(keptMark))
	if !keepsDice(kind) || !found || len(rest) < 4 {
		return row, nil
	}
	end := len(rest) - 4
	size := int(binary.BigEndian.Uint32(rest[end:]))
	var dice []KeptDie
	if size > end || json.Unmarshal(rest[end-size:end], &dice) != nil {
		return row, nil
	}
	return rest[:end-size], dice
}

// Matched is the dice an answer counts and their faces: each die takes the face kept for the same giver (the effect or the
// maneuver, with its key, sides and sign), the dice of one giver in order. A die with no kept face is left out (an effect
// that began while the question waited), and so is a kept face with no die (one that ended).
func Matched[D any](dice []D, of func(D) KeptDie, kept []KeptDie) ([]D, []int32) {
	var out []D
	var faces []int32
	used := make([]bool, len(kept))
	for _, d := range dice {
		want := of(d).giver()
		for i, k := range kept {
			if !used[i] && k.giver() == want {
				used[i] = true
				out, faces = append(out, d), append(faces, k.Face)
				break
			}
		}
	}
	return out, faces
}
