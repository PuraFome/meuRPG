package effectmods

import (
	"encoding/json"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// kindInert marks the row of an effect that is on a creature and gives it nothing: a feature's effect on a target it
// takes no hold of (#869). The row has no condition and no other modifier, so nothing of it is in force. The master
// and the creature's own player read the row as it is; every other reader is told of it as of one that holds, from the
// effect's definition.
const kindInert = "inert"

// Inert are the modifiers of a row that gives nothing.
func Inert() []rules.EffectModifier { return []rules.EffectModifier{{Kind: kindInert}} }

// IsInert says the stored modifiers are those of a row that gives nothing.
func IsInert(body []byte) bool {
	var mods []rules.EffectModifier
	_ = json.Unmarshal(body, &mods) // a value this package's callers wrote
	return slices.ContainsFunc(mods, isMarker)
}

// InForce are the modifiers without the marker, which is none of them.
func InForce(mods []rules.EffectModifier) []rules.EffectModifier {
	return slices.DeleteFunc(mods, isMarker)
}

func isMarker(m rules.EffectModifier) bool { return m.Kind == kindInert }
