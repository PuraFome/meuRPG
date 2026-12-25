package play

import (
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/effectmods"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/riders"
)

// A feature's effect on a target it takes no hold of is a row that gives nothing (effectmods.Inert), and a player who
// reads another's creature is told of it as of one that holds (#869): otherwise what is missing would say what the
// creature is immune to, which is the master's and the creature's own player's to know. Every read of an effect for
// such a player goes through here; no rule does, so that what is rolled stays the truth.

// characterConditionNames are the names of the conditions of an effect on a character, as the reader gets them:
// others is a player who reads another's character, to whom a condition with no outward sign is not told (RN-10).
func characterConditionNames(r playdb.CharacterEffect, names func(string) string, others bool) (out []string) {
	conditions := r.ConditionKeys
	if others {
		conditions = effectmods.Told(r.Modifiers, conditions)
	}
	for _, k := range conditions {
		if !others || !slices.Contains(ownerOnlyConditions, k) {
			out = append(out, names(k))
		}
	}
	return out
}

// toldRow is the row as such a player is told of it.
func toldRow(st playdb.CombatantState) playdb.CombatantState {
	st.ConditionKeys = effectmods.Told(st.Modifiers, st.ConditionKeys)
	return st
}

// tellConditions keeps, on the event of the conditions the master marked, the lists a player who does not own the
// creature reads in the log, from the effects on it before and after. On a creature with a feature's effect, held or
// not, they are the marked conditions and those its effects are told with, in one order, so that the line says nothing
// of which it is.
func (ev *actionEvent) tellConditions(before, after []playdb.CombatantState) {
	ofFeature := func(st playdb.CombatantState) bool {
		return st.CombatantID == ev.Actor && conv.OrZero(st.SourceKind) == riders.Feature
	}
	if !slices.ContainsFunc(before, ofFeature) && !slices.ContainsFunc(after, ofFeature) {
		return
	}
	told := func(conditions []string, rows []playdb.CombatantState) []string {
		out := slices.Clone(conditions)
		for _, st := range rows {
			if st.CombatantID == ev.Actor {
				out = append(out, effectmods.Told(st.Modifiers, st.ConditionKeys)...)
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	ev.CondTold, ev.CondToldBefore = told(ev.Conditions, after), told(ev.CondBefore, before)
}

// asTold is the combat as the viewer is told of it: on each creature that is not theirs and carries a row that gives
// nothing, the row and the creature's conditions are those of an effect that holds.
func (d *encounterData) asTold(v combatViewer) *encounterData {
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
				out.states[j], told = toldRow(st), true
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
		out.cs[i].Conditions, out.cs[i].EffectConditions, out.cs[i].OwnConditions = st.conds, st.derived, st.own
	}
	return &out
}
