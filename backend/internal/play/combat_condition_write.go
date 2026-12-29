package play

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/conditions"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// writeConditions is the write of a combatant's conditions outside the effects' refresh. given are the conditions the
// write's source gives (a second source of one an effect gives), taken those whose own source ends.
func writeConditions(ctx context.Context, c *combatTx, who *playdb.Combatant, list, given, taken []string) error {
	own := conditions.Own(list, who.EffectConditions, who.OwnConditions, given, taken)
	if slices.Equal(list, who.Conditions) && slices.Equal(own, who.OwnConditions) {
		return nil
	}
	c.noteOwn(*who, own)
	if err := c.q.SetCombatantConditions(ctx, playdb.SetCombatantConditionsParams{ID: who.ID, Conditions: nonNil(list), OwnConditions: own}); err != nil {
		return fmt.Errorf("set the conditions: %w", err)
	}
	who.Conditions, who.OwnConditions = list, own
	// A source, and the note that it lasts (RN-39), end when the condition stops standing by itself.
	standing, all := manualConditions(*who), readConditionSources(who.ConditionSources)
	kept := slices.DeleteFunc(slices.Clone(all), func(cs conditionSource) bool { return !slices.Contains(standing, cs.Condition) })
	if len(kept) == len(all) {
		return nil
	}
	return setConditionSources(ctx, c, who, kept)
}

// conditionsBefore is own_conditions and condition_sources before the change first wrote them, by combatant, for its undo.
type conditionsBefore struct {
	OwnBefore     map[string][]string        `json:"own_before,omitempty"`
	SourcesBefore map[string]json.RawMessage `json:"sources_before,omitempty"`
}

func setConditionSources(ctx context.Context, c *combatTx, who *playdb.Combatant, sources []conditionSource) error {
	if _, noted := c.SourcesBefore[who.ID]; !noted {
		if c.SourcesBefore == nil {
			c.SourcesBefore = map[string]json.RawMessage{}
		}
		c.SourcesBefore[who.ID] = who.ConditionSources
	}
	raw := mustJSON(append([]conditionSource{}, sources...))
	if err := c.q.SetCombatantConditionSources(ctx, playdb.SetCombatantConditionSourcesParams{ID: who.ID, ConditionSources: raw}); err != nil {
		return fmt.Errorf("set the sources of the conditions: %w", err)
	}
	who.ConditionSources = raw
	return nil
}

// noteOwn keeps what own_conditions held before the change's first write of it.
func (c *combatTx) noteOwn(who playdb.Combatant, next []string) {
	if _, noted := c.OwnBefore[who.ID]; noted || slices.Equal(who.OwnConditions, next) {
		return
	}
	if c.OwnBefore == nil {
		c.OwnBefore = map[string][]string{}
	}
	c.OwnBefore[who.ID] = who.OwnConditions
}

// conditionsBack puts both back once everything else is: own_conditions, then the sources.
func conditionsBack(ctx context.Context, c *combatTx, before conditionsBefore) error {
	if len(before.OwnBefore)+len(before.SourcesBefore) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	for _, who := range cs {
		if was, ok := before.OwnBefore[who.ID]; ok {
			if err := writeConditions(ctx, c, &who, who.Conditions, was, conditions.Without(who.OwnConditions, was)); err != nil {
				return err
			}
		}
		if was, ok := before.SourcesBefore[who.ID]; ok {
			if err := setConditionSources(ctx, c, &who, readConditionSources(was)); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepFallsProne makes the Prone that comes with Unconscious stand by itself, also when an effect gave Prone already.
func (st *effectState) keepFallsProne(cb playdb.Combatant) {
	if !slices.Contains(cb.Conditions, unconscious) && slices.Contains(st.derived, unconscious) && slices.Contains(st.derived, contestrule.CondProne) {
		st.own = appendOnce(st.own, contestrule.CondProne)
	}
}
