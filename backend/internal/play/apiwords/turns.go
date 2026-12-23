package apiwords

import (
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// SunTrait is the sunlight trait the stat block of a monster has, none for a key that is not one.
func SunTrait(content *rules.Content, monsterKey string) playv1.SunlightTrait {
	d, ok := content.MonsterDerived(monsterKey)
	if !ok {
		return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
	}
	for _, f := range d.Features {
		switch {
		case strings.HasSuffix(f.Key, "#sunlight-weakness"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_WEAKNESS
		case strings.HasSuffix(f.Key, "#sunlight-sensitivity"):
			return playv1.SunlightTrait_SUNLIGHT_TRAIT_SENSITIVITY
		}
	}
	return playv1.SunlightTrait_SUNLIGHT_TRAIT_UNSPECIFIED
}

// EffectPhase is the moment of a turn an effect acts at, as the API says it.
func EffectPhase(p string) playv1.EffectPhase {
	switch p {
	case combat.PhaseStart:
		return playv1.EffectPhase_EFFECT_PHASE_START
	case combat.PhaseEnd:
		return playv1.EffectPhase_EFFECT_PHASE_END
	}
	return playv1.EffectPhase_EFFECT_PHASE_UNSPECIFIED
}

// MoveRefusal is why a move to the square cannot be made: too costly unless something
// stops it, and then an enemy, an occupant or a wall.
func MoveRefusal(mv grid.Move, occ grid.OccupantMap, sq grid.Square) playv1.MoveRefusal {
	switch {
	case mv.Blocked && mv.By == grid.StopOccupied:
		if _, here := occ.At(sq); here {
			return playv1.MoveRefusal_MOVE_REFUSAL_OCCUPIED
		}
		return playv1.MoveRefusal_MOVE_REFUSAL_ENEMY
	case mv.Blocked:
		return playv1.MoveRefusal_MOVE_REFUSAL_WALL
	}
	return playv1.MoveRefusal_MOVE_REFUSAL_TOO_COSTLY
}

// SpellReasonSentence is the sentence of a spell's reason, empty for the codes that keep the screen's words.
func SpellReasonSentence(code rulesv1.DisabledReasonCode, name string, economy rulesv1.ActionEconomy) string {
	switch code {
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_CASTING_TIME_TOO_LONG:
		return name + " demora demais para conjurar em um combate."
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_BONUS_ACTION_SPELL_LIMIT:
		if economy == rulesv1.ActionEconomy_ACTION_ECONOMY_BONUS_ACTION {
			return "Você já conjurou outra magia neste turno: junto com " + name + ", uma magia de ação bônus, só cabe um truque de 1 ação."
		}
		return "Você já conjurou uma magia de ação bônus neste turno: " + name + " não cabe, só um truque de 1 ação."
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ARMOR_NOT_PROFICIENT:
		return "Armadura ou escudo sem proficiência: " + name + " não pode ser conjurada."
	}
	return ""
}

// Reasons are the reasons of the disabled lines of a turn.
func Reasons(o *rulesv1.TurnOptions) []*rulesv1.DisabledReason {
	var out []*rulesv1.DisabledReason
	for _, a := range o.GetAttacks() {
		out = append(out, a.GetReason())
	}
	for _, sp := range o.GetSpells() {
		out = append(out, sp.GetReason())
	}
	for _, a := range append(append([]*rulesv1.ActionOption{}, o.GetStandardActions()...), o.GetFeatureActions()...) {
		out = append(out, a.GetReason())
	}
	return out
}
