package effecttext

import (
	"fmt"
	"strings"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Reading is who reads the sentence of an effect: the names of the feature, of the target and of the attacker as they
// read them, and whether the attacker is theirs ("você").
type Reading struct {
	Feature, Target, Attacker string
	Own                       bool
}

// Sentence says what the effect does to the target and until when, its holder being the attacker. It is never empty.
func Sentence(def *rules.EffectDef, r Reading, names func(string) string) string {
	clauses := make([]string, 0, len(def.Modifiers)+len(def.Conditions))
	for _, m := range def.Modifiers {
		if c := clause(m, r); c != "" {
			clauses = append(clauses, c)
		}
	}
	for _, k := range def.Conditions {
		if n := names(k); n != "" {
			clauses = append(clauses, r.Target+" fica "+n)
		}
	}
	if len(clauses) == 0 {
		clauses = append(clauses, r.Target+" recebe o efeito de "+r.Feature)
	}
	what := JoinAnd(clauses)
	turn := "do seu próximo turno"
	if !r.Own {
		turn = "do próximo turno de " + r.Attacker
	}
	d := def.Duration
	switch {
	case d == nil:
		return what + "."
	case d.Kind == rules.EffectDurationUntilStartOfTurnOf:
		for _, article := range []string{"O ", "A "} {
			if rest, ok := strings.CutPrefix(what, article); ok {
				what = strings.ToLower(article) + rest
			}
		}
		return "Até o começo " + turn + ", " + what + "."
	case d.Kind == rules.EffectDurationRounds && d.Rounds == 1:
		return what + " por 1 rodada."
	case d.Kind == rules.EffectDurationRounds:
		return fmt.Sprintf("%s por %d rodadas.", what, d.Rounds)
	}
	return what + " até o fim " + turn + "."
}

// clause is what one modifier does to the target: a sentence of its own for the ones a hit most often leaves, else
// the tag its card has.
func clause(m rules.EffectModifier, r Reading) string {
	change := func(of string, n int, size string) string {
		verb := "aumenta"
		if n < 0 {
			verb = "cai"
		}
		return fmt.Sprintf("%s de %s %s %s", of, r.Target, verb, size)
	}
	switch m.Kind {
	case rules.ModifierAttackDisadvantage:
		if !m.ExceptSource {
			return r.Target + " tem desvantagem nos ataques"
		}
		spared := "você"
		if !r.Own {
			spared = r.Attacker
		}
		return r.Target + " tem desvantagem para atacar quem não for " + spared
	case rules.ModifierSpeedAdd:
		return change("O deslocamento", m.Value, rules.MetersPT(max(m.Value, -m.Value)))
	case rules.ModifierSpeedMultiplier:
		return fmt.Sprintf("O deslocamento de %s fica em %d%%", r.Target, m.Value)
	case rules.ModifierACBonus:
		return change("A CA", m.Value, fmt.Sprint(max(m.Value, -m.Value)))
	}
	tag := strings.Join(rules.EffectTagsPT([]rules.EffectModifier{m}), ", ")
	if tag == "" {
		return ""
	}
	return r.Target + " fica com " + tag
}
