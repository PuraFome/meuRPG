package effecttext

import (
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// SaveText is what the sheet says of the saving throw an effect asks: no number, only the
// ability and what a pass or a failure does.
func SaveText(def *rules.EffectDef, phase string, names func(string) string, endAbility, startAbility string) string {
	ability := names(endAbility)
	if phase == combat.PhaseStart {
		ability = names(startAbility)
	}
	switch {
	case phase == combat.PhaseStart && def != nil && def.StartSave != nil && def.StartSave.OnFail != "":
		return "Você começa o turno dentro do efeito. Teste de resistência de " + ability + ". Se falhar, o efeito prende você: " + names(def.StartSave.OnFail) + "."
	case def != nil && def.EndSave != nil && def.EndSave.OnPass == "end":
		return "Teste de resistência de " + ability + ". Se passar, o efeito acaba sobre você. Se falhar, ele continua."
	}
	return "Teste de resistência de " + ability + "."
}
