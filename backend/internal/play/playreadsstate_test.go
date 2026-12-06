package play

import (
	"slices"
	"strings"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The reads of a combatant's hit points, conditions, effects and state, and of the vitals of a character outside a combat.

// vitals are the vitals of a party character, as the master reads them.
func (p *playRun) vitals(label string) *playv1.CharacterVitals {
	id := p.chars[label].GetId()
	for _, v := range playCall(p, p.master.play.GetLiveSession, &playv1.GetLiveSessionRequest{CampaignId: p.camp}).GetVitals() {
		if v.GetCharacterId() == id {
			return v
		}
	}
	playFail("no vitals of %q", label)
	return nil
}

// labelOf is the label of a combatant, or "" for none.
func (p *playRun) labelOf(id string) string {
	for label, own := range p.ids {
		if own == id {
			return label
		}
	}
	return ""
}

var combatantHitPoints = map[string]func(*playv1.Combatant) int32{
	"current":   (*playv1.Combatant).GetHitPointsCurrent,
	"max":       (*playv1.Combatant).GetHitPointsMax,
	"temporary": (*playv1.Combatant).GetHitPointsTemporary,
}

var vitalsHitPoints = map[string]func(*playv1.CharacterVitals) int32{
	"current":   (*playv1.CharacterVitals).GetHitPointsCurrent,
	"max":       (*playv1.CharacterVitals).GetHitPointsMax,
	"temporary": (*playv1.CharacterVitals).GetHitPointsTemporary,
}

func playReadHitPoints(p *playRun, sel map[string]any) observed {
	which, who := selString(sel, "which"), selString(sel, "who")
	if p.encID == "" {
		get, ok := vitalsHitPoints[which]
		if !ok {
			playFail("the runner does not read hit points %q", which)
		}
		return observed{"value": int(get(p.vitals(who)))}
	}
	get, ok := combatantHitPoints[which]
	if !ok {
		playFail("the runner does not read hit points %q", which)
	}
	return observed{"value": int(get(p.combatant(who)))}
}

func playReadDefeated(p *playRun, sel map[string]any) observed {
	return observed{"value": p.combatant(selString(sel, "who")).GetDefeated()}
}

// playReadConditionSource reads where a condition came from; a condition set by hand has no source.
func playReadConditionSource(p *playRun, sel map[string]any) observed {
	return conditionSourceOf(p.combatant(selString(sel, "who")), selString(sel, "who"), selString(sel, "condition"), p.labelOf)
}

// conditionSourceOf is the source of one condition a combatant holds; a condition set by hand has none.
func conditionSourceOf(c *playv1.Combatant, who, key string, labelOf func(string) string) observed {
	if !slices.Contains(c.GetConditions(), key) {
		playFail("%s does not hold %s", who, key)
	}
	for _, s := range c.GetConditionSources() {
		if s.GetConditionKey() == key {
			return observed{"from": s.GetSourceLabel(), "ends": enumWord(s.GetEndsPhase(), "STATE_PHASE_"), "of": labelOf(s.GetEndsCombatantId())}
		}
	}
	return observed{"absent": true}
}

func playReadExhaustion(p *playRun, sel map[string]any) observed {
	who := selString(sel, "who")
	if p.encID == "" {
		return observed{"value": int(p.vitals(who).GetExhaustionLevel())}
	}
	return observed{"value": int(p.combatant(who).GetExhaustionLevel())}
}

// playReadEffects lists the effects on a combatant, or on a character outside a combat, sorted by source.
func playReadEffects(p *playRun, sel map[string]any) observed {
	who := selString(sel, "who")
	if p.encID == "" {
		return observed{"value": p.characterEffects(who)}
	}
	list := []map[string]any{}
	for _, f := range p.combatant(who).GetEffects() {
		list = append(list, p.effectOf(f))
	}
	sortBySource(list)
	return observed{"value": list}
}

func sortBySource(list []map[string]any) {
	slices.SortStableFunc(list, func(a, b map[string]any) int { return strings.Compare(a["source"].(string), b["source"].(string)) })
}

// effectOf is a lasting effect of a combat as a scenario reads it; rounds_left is absent when the effect has none.
func (p *playRun) effectOf(f *playv1.LastingEffect) map[string]any {
	keys := slices.Clone(f.GetConditionKeys())
	slices.Sort(keys)
	out := map[string]any{
		"source": f.GetSourceKey(), "caster": p.labelOf(f.GetCasterId()),
		"duration": enumWord(f.GetDurationKind(), "EFFECT_DURATION_KIND_"), "conditions": append([]string{}, keys...),
	}
	if f.RoundsLeft != nil {
		out["rounds_left"] = int(f.GetRoundsLeft())
	}
	return out
}

// characterEffects lists the effects on a character outside a combat, sorted by source.
func (p *playRun) characterEffects(label string) []map[string]any {
	id := p.chars[label].GetId()
	list := []map[string]any{}
	for _, e := range playCall(p, p.master.lasting.ListCharacterEffects, &playv1.ListCharacterEffectsRequest{CampaignId: p.camp}).GetEffects() {
		if e.GetCharacterId() != id {
			continue
		}
		out := map[string]any{"source": e.GetSourceKey(), "concentration": e.GetConcentration()}
		if e.SecondsLeft != nil {
			out["seconds_left"] = int(e.GetSecondsLeft())
		}
		list = append(list, out)
	}
	sortBySource(list)
	return list
}

// characterConditions are the condition keys of the effects on a character outside a combat, sorted.
func (p *playRun) characterConditions(label string) []string {
	keys := []string{}
	for _, e := range p.characterEffects(label) {
		if key := e["source"].(string); strings.HasPrefix(key, "condition:") {
			keys = append(keys, key)
		}
	}
	return keys
}

func playReadConcentration(p *playRun, sel map[string]any) observed {
	return observed{"value": p.combatant(selString(sel, "who")).GetConcentrationSpell()}
}

func playReadState(p *playRun, sel map[string]any) observed {
	return stateWord(p.combatant(selString(sel, "who")))
}

// stateWord is the state word of a combatant.
func stateWord(c *playv1.Combatant) observed {
	if c.GetState() == playv1.CombatantState_COMBATANT_STATE_UNSPECIFIED {
		playFail("%s has no state", c.GetLabel())
	}
	return observed{"value": enumWord(c.GetState(), "COMBATANT_STATE_")}
}

var deathSaveCounts = map[string]func(*playv1.Combatant) int32{
	"successes": (*playv1.Combatant).GetDeathSuccesses,
	"failures":  (*playv1.Combatant).GetDeathFailures,
}

func playReadDeathSaves(p *playRun, sel map[string]any) observed {
	get, ok := deathSaveCounts[selString(sel, "which")]
	if !ok {
		playFail("the runner does not read death saves %q", selString(sel, "which"))
	}
	return observed{"value": int(get(p.combatant(selString(sel, "who"))))}
}

// playReadHidden reads whether the combatant is hidden from a creature after a Hide, not the master's token flag.
func playReadHidden(p *playRun, sel map[string]any) observed {
	res := playCall(p, p.master.combat.GetTurnOptions, &playv1.GetTurnOptionsRequest{
		CampaignId: p.camp, EncounterId: p.encID, CombatantId: p.id(selString(sel, "who")),
	})
	return observed{"value": res.GetContestState().GetHidden()}
}
