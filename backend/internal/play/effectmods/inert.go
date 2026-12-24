package effectmods

import (
	"encoding/json"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// kindInert marks the row of an effect that is on a creature and gives it nothing: a feature's effect on a target it
// takes no hold of (#869). The row has no condition and no other modifier, so nothing of it is in force. The marker
// keeps the conditions the effect had when it landed: the master and the creature's own player read the row as it is,
// every other reader is told of it with those conditions, as of one that holds.
const kindInert = "inert"

// Inert are the modifiers of a row that gives nothing and is told with these conditions.
func Inert(told []string) []rules.EffectModifier {
	return []rules.EffectModifier{{Kind: kindInert, Conditions: told}}
}

// IsInert says the stored modifiers are those of a row that gives nothing.
func IsInert(body []byte) bool {
	_, inert := marker(body)
	return inert
}

// Told are the conditions a row is told with to a player who does not own its creature: its own, or the marker's.
func Told(body []byte, conditions []string) []string {
	if m, inert := marker(body); inert {
		return m.Conditions
	}
	return conditions
}

// InForce are the modifiers without the marker, which is none of them.
func InForce(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(mods, isMarker)
}

func marker(body []byte) (rules.EffectModifier, bool) {
	var mods []rules.EffectModifier
	_ = json.Unmarshal(body, &mods) // a value this package's callers wrote
	if i := slices.IndexFunc(mods, isMarker); i >= 0 {
		return mods[i], true
	}
	return rules.EffectModifier{}, false
}

func isMarker(m rules.EffectModifier) bool { return m.Kind == kindInert }
