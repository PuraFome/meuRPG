package play

import (
	"context"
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
	had := who.Conditions
	who.Conditions, who.OwnConditions = list, own
	// The source of a condition that left, and the note that it lasts (RN-39), stay, so that an undo brings them back
	// with it, until the condition is given afresh. Who reads a source skips the ones of an absent condition.
	kept := slices.DeleteFunc(readConditionSources(who.ConditionSources), func(cs conditionSource) bool {
		if cs.Lasts || cs.SourceID != "" {
			return slices.Contains(given, cs.Condition) && !slices.Contains(had, cs.Condition)
		}
		return !slices.Contains(list, cs.Condition)
	})
	if len(kept) == len(readConditionSources(who.ConditionSources)) {
		return nil
	}
	return setConditionSources(ctx, c, who, kept)
}

func setConditionSources(ctx context.Context, c *combatTx, who *playdb.Combatant, sources []conditionSource) error {
	raw := mustJSON(append([]conditionSource{}, sources...))
	if err := c.q.SetCombatantConditionSources(ctx, playdb.SetCombatantConditionSourcesParams{ID: who.ID, ConditionSources: raw}); err != nil {
		return fmt.Errorf("set the sources of the conditions: %w", err)
	}
	who.ConditionSources = raw
	return nil
}

// noteOwn keeps what own_conditions held before the change's first write of it, for the event's undo.
func (c *combatTx) noteOwn(who playdb.Combatant, next []string) {
	if _, noted := c.ownBefore[who.ID]; noted || slices.Equal(who.OwnConditions, next) {
		return
	}
	if c.ownBefore == nil {
		c.ownBefore = map[string][]string{}
	}
	c.ownBefore[who.ID] = who.OwnConditions
}

// ownBack puts back what own_conditions held before the undone action, once everything else is back.
func ownBack(ctx context.Context, c *combatTx, before map[string][]string) error {
	if len(before) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	for _, who := range cs {
		was, ok := before[who.ID]
		if !ok {
			continue
		}
		if err := writeConditions(ctx, c, &who, who.Conditions, was, conditions.Without(who.OwnConditions, was)); err != nil {
			return err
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
