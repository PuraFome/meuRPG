package castrow

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
)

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

// NonNil is t, never nil: what a cast keeps of its targets.
func NonNil(t []Target) []Target {
	if t == nil {
		return []Target{}
	}
	return t
}

// IndexOf is the place of the character among the targets, -1 for none.
func IndexOf(targets []Target, characterID string) int {
	return slices.IndexFunc(targets, func(t Target) bool { return t.ID == characterID })
}

// OwnVitals keeps the vitals a caller may read: the master reads every one, a
// player their own character's.
func OwnVitals(vitals []*playv1.CharacterVitals, master bool, userID string) []*playv1.CharacterVitals {
	if master {
		return vitals
	}
	var out []*playv1.CharacterVitals
	for _, v := range vitals {
		if v != nil && v.GetPlayerUserId() == userID {
			out = append(out, v)
		}
	}
	return out
}
