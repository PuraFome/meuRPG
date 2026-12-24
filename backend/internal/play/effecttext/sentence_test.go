package effecttext

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The sentence of a lasting effect an offer would leave (#869). The effects are invented.
func TestSentenceSaysWhatTheEffectDoesAndUntilWhen(t *testing.T) {
	t.Parallel()
	names := func(k string) string { return map[string]string{"condition:prone": "Caído"}[k] }
	def := func(kind string, rounds int, conds []string, mods ...rules.EffectModifier) *rules.EffectDef {
		return &rules.EffectDef{Conditions: conds, Modifiers: mods, Duration: &rules.EffectDuration{Kind: kind, Rounds: rounds}}
	}
	end, start := rules.EffectDurationUntilEndOfTurnOf, rules.EffectDurationUntilStartOfTurnOf
	slow := rules.EffectModifier{Kind: rules.ModifierSpeedAdd, Value: -10}
	goad := rules.EffectModifier{Kind: rules.ModifierAttackDisadvantage, ExceptSource: true}
	for name, tc := range map[string]struct {
		def  *rules.EffectDef
		own  bool
		want string
	}{
		"slow, own":            {def(end, 0, nil, slow), true, "O deslocamento de Goblin 2 cai 3 m até o fim do seu próximo turno."},
		"slow, other":          {def(end, 0, nil, slow), false, "O deslocamento de Goblin 2 cai 3 m até o fim do próximo turno de Mirela."},
		"goad, own":            {def(start, 0, nil, goad), true, "Até o começo do seu próximo turno, Goblin 2 tem desvantagem para atacar quem não for você."},
		"goad, other":          {def(start, 0, nil, goad), false, "Até o começo do próximo turno de Mirela, Goblin 2 tem desvantagem para atacar quem não for Mirela."},
		"condition and rounds": {def(rules.EffectDurationRounds, 2, []string{"condition:prone"}), true, "Goblin 2 fica Caído por 2 rodadas."},
		"one round":            {def(rules.EffectDurationRounds, 1, []string{"condition:prone"}), true, "Goblin 2 fica Caído por 1 rodada."},
		"nothing to say":       {def(end, 0, nil), true, "Goblin 2 recebe o efeito de Golpe de Teste até o fim do seu próximo turno."},
	} {
		r := Reading{Feature: "Golpe de Teste", Target: "Goblin 2", Attacker: "Mirela", Own: tc.own}
		if got := Sentence(tc.def, r, names); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
