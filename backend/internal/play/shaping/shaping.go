// Package shaping holds what play works out from plain values alone, with no store: a digest, a length, the names and the
// dice and names a sheet or a cast has, and what a cast reveals.
package shaping

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/tablerules"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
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

// JsonbTextLen is the length of the text form of compact JSON that the database checks:
// JSONB writes ": " and ", " where compact JSON writes ":" and ",", one byte more for
// each one outside a string.
func JsonbTextLen(compact []byte) int {
	n, inString, escaped := len(compact), false, false
	for _, b := range compact {
		switch {
		case escaped:
			escaped = false
		case inString && b == '\\':
			escaped = true
		case b == '"':
			inString = !inString
		case !inString && (b == ',' || b == ':'):
			n++
		}
	}
	return n
}

// RevealDecision says what a cast does to the hidden creatures it hit: reveal them,
// or ask the master. Neither means they stay hidden. The master's own choice wins;
// without it the table's rule decides, and a rule that asks makes the cast hold the
// turn, whoever casts.
func RevealDecision(rule tablerules.HiddenAreaHitRule, choice *bool) (reveal, ask bool) {
	if choice != nil {
		return *choice, false
	}
	switch rule {
	case tablerules.HiddenAreaHitsKeepHidden:
		return false, false
	case tablerules.HiddenAreaHitsAsk:
		return false, true
	}
	return true, false
}

// SheetActionName is the name of the key among the attacks, the actions and the feature
// actions of a sheet, in that order; found says the sheet has the key.
func SheetActionName(sheet link.Sheet, key string) (name string, found bool) {
	for _, a := range sheet.Attacks {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.Actions {
		if a.Key == key {
			return a.Name, true
		}
	}
	for _, a := range sheet.FeatureActions {
		if a.Key == key {
			return a.Name, true
		}
	}
	return "", false
}

// WithoutDuplicatePin is the request as the caller sent it: what its idempotency key is bound to, so that the retry of a cast
// whose held d20 kept the duplicates' is the same request.
func WithoutDuplicatePin(req *playv1.CastSpellRequest) *playv1.CastSpellRequest {
	if req.GetDuplicatePin() == nil {
		return req
	}
	sent, _ := proto.Clone(req).(*playv1.CastSpellRequest)
	sent.DuplicatePin = nil
	return sent
}

// DefAtSlot is the effect as a cast levelsAbove slot levels above the spell's own makes it: the
// damage of its trigger grows (Acid Arrow's later damage). The catalogue's entry is not changed.
func DefAtSlot(def *rules.EffectDef, levelsAbove int) *rules.EffectDef {
	if def.Trigger == nil || def.Trigger.PerSlotLevel == "" || levelsAbove < 1 {
		return def
	}
	cast, trigger := *def, *def.Trigger
	trigger.Dice = trigger.DiceAt(levelsAbove)
	cast.Trigger = &trigger
	return &cast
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

// SlotUsedAfter is the count of used slots after a spend or a give-back; false when a spend
// finds none free. A give-back above the total is cut to it, and never goes below 0.
func SlotUsedAfter(current, total, delta int32) (int32, bool) {
	used := current + delta
	if used > total {
		if delta >= 0 {
			return 0, false
		}
		used = total
	}
	return max(used, 0), true
}

// RollsDice says the spell rolls dice the caster must provide: a healing spell with
// dice (Supreme Healing uses the highest number instead of rolling) and a spell that
// gives temporary hit points.
func RollsDice(osp link.OutsideSpell) bool {
	switch osp.Effect {
	case link.EffectHeal:
		return osp.Spell.Heal != nil && osp.Spell.Heal.Count > 0 && !osp.Healing.Supreme
	case link.EffectTempHP:
		return osp.Spell.HP != nil && osp.Spell.HP.Pool.Count > 0
	}
	return false
}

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
