package play

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/effectmods"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A feature's effect on a target it takes no hold of is a row that gives nothing (effectmods.Inert), and a player who
// reads another's creature is told of it as of one that holds (#869): otherwise what is missing would say what the
// creature is immune to, which is the master's and the creature's own player's to know. Every read of an effect for
// such a player goes through here; no rule does, so that what is rolled stays the truth.

// toldConditions are the conditions an effect's row is told with to a player who does not own its creature.
func toldConditions(content *rules.Content, key string, modifiers []byte, conditions []string) []string {
	if !effectmods.IsInert(modifiers) {
		return conditions
	}
	if def, ok := content.CombatEffect(key); ok {
		return def.Conditions
	}
	return conditions
}

// characterConditionNames are the names of the conditions of an effect on a character, as the reader gets them:
// others is a player who reads another's character, to whom a condition with no outward sign is not told (RN-10).
func characterConditionNames(r playdb.CharacterEffect, names func(string) string, content *rules.Content, others bool) (out []string) {
	conditions := r.ConditionKeys
	if others {
		conditions = toldConditions(content, r.SourceKey, r.Modifiers, conditions)
	}
	for _, k := range conditions {
		if !others || !slices.Contains(ownerOnlyConditions, k) {
			out = append(out, names(k))
		}
	}
	return out
}

// toldRow is the row as such a player is told of it.
func toldRow(content *rules.Content, st playdb.CombatantState) playdb.CombatantState {
	st.ConditionKeys = toldConditions(content, conv.OrZero(st.SourceKey), st.Modifiers, st.ConditionKeys)
	return st
}

// asTold is the combat as the viewer is told of it: on each creature that is not theirs and carries a row that gives
// nothing, the row and the creature's conditions are those of an effect that holds.
func (d *encounterData) asTold(content *rules.Content, v combatViewer) *encounterData {
	if !slices.ContainsFunc(d.states, func(st playdb.CombatantState) bool { return effectmods.IsInert(st.Modifiers) }) {
		return d
	}
	out := *d
	out.cs, out.states = slices.Clone(d.cs), slices.Clone(d.states)
	for i, c := range out.cs {
		if v.readsRulesOf(c) { // the master and the creature's own player: what it is immune to is theirs to read
			continue
		}
		told := false
		for j, st := range out.states {
			if st.CombatantID == c.ID && effectmods.IsInert(st.Modifiers) {
				out.states[j], told = toldRow(content, st), true
			}
		}
		if !told {
			continue
		}
		level := 0
		if slices.Contains(c.EffectConditions, conditionExhaustion) {
			level = 1 // only whether the creature carries it matters here
		}
		st := effectStateOf(c, level, slices.DeleteFunc(slices.Clone(out.states), func(st playdb.CombatantState) bool { return !isEffect(st) }))
		out.cs[i].Conditions, out.cs[i].EffectConditions = st.conds, st.derived
	}
	return &out
}
