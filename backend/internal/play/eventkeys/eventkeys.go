// Package eventkeys reads and makes what tells a retry of a write from another one, and cuts a list to fit an event.
package eventkeys

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// StartDigest identifies what a StartEncounter asks for (every field but the idempotency key), so a
// retry with the same key and another request is told apart from a true retry. The event of the
// start keeps it; the monsters, their modes, the participants, the mode, the point and the name
// are all in it.
func StartDigest(req *playv1.StartEncounterRequest) string {
	c, ok := proto.Clone(req).(*playv1.StartEncounterRequest)
	if !ok {
		return "" // never: Clone returns the type it was given
	}
	c.IdempotencyKey = ""
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
	if err != nil {
		return "" // never: a message of this package
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// SameStart says whether the stored event of a start was made by a request with this digest. An
// event written before the digest existed has none and is taken as the same.
func SameStart(payload []byte, digest string) bool {
	var ev struct {
		Digest string `json:"digest"`
	}
	if json.Unmarshal(payload, &ev) != nil || ev.Digest == "" {
		return true
	}
	return ev.Digest == digest
}

// EncounterID is the combat a stored event names in its payload, empty when it names none.
func EncounterID(payload []byte) string {
	var ev struct {
		EncounterID string `json:"encounter_id"`
	}
	if json.Unmarshal(payload, &ev) != nil {
		return ""
	}
	return ev.EncounterID
}

// FitPrefix is how many of the first n items fit: the largest count from 1 to n
// for which fits is true (1 when none does: an item cannot be split further).
func FitPrefix(n int, fits func(count int) bool) int {
	for count := n; count > 1; count-- {
		if fits(count) {
			return count
		}
	}
	return min(n, 1)
}
