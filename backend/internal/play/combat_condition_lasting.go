package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A condition that lasts more than a minute, or until a cure, outlives the fight (RN-39). The fight notes it among the
// condition's sources; at its end, or when the combatant leaves, it becomes an effect of the character, which the master
// ends. Petrified needs no note: only magic ends it.

const conditionPetrified = "condition:petrified"

// noteLasting notes on the combatant that the condition it has outlives the fight, when it does.
func noteLasting(ctx context.Context, c *combatTx, who playdb.Combatant, key string, outlasts bool) error {
	if !outlasts {
		return nil
	}
	who, err := asNow(ctx, c, who)
	if err != nil {
		return err
	}
	note := conditionSource{Condition: key, Lasts: true}
	sources := readConditionSources(who.ConditionSources)
	if !slices.Contains(manualConditions(who), key) || slices.Contains(sources, note) {
		return nil
	}
	return setConditionSources(ctx, c, &who, append(sources, note))
}

// noteTrapLasting notes the conditions of a firing that outlive the fight.
func noteTrapLasting(ctx context.Context, c *combatTx, effect *rulesv1.TrapEffect, cc trapCaughtEvent) error {
	for _, tc := range append(slices.Clone(effect.GetConditions()), effect.GetSave().GetOnFail().GetCondition()) {
		if !slices.Contains(cc.Conditions, tc.GetConditionKey()) {
			continue
		}
		if err := noteLasting(ctx, c, playdb.Combatant{ID: cc.Target}, tc.GetConditionKey(), rules.Outlasts(tc.GetDurationPt())); err != nil {
			return err
		}
	}
	return nil
}

// keepLastingConditions gives the character of a combatant that keeps its effects one effect for each condition it has
// that outlives the fight, unless it has one of that condition with no clock already. The master ends it.
func (s *Service) keepLastingConditions(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	sources := readConditionSources(who.ConditionSources)
	keys := slices.DeleteFunc(manualConditions(who), func(k string) bool {
		return k != conditionPetrified && !slices.Contains(sources, conditionSource{Condition: k, Lasts: true})
	})
	if len(keys) == 0 {
		return nil
	}
	has, err := c.q.ListCharacterEffects(ctx, []string{who.CharacterID})
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	for _, key := range keys {
		if slices.ContainsFunc(has, func(e playdb.CharacterEffect) bool { return e.SourceKey == key && e.SecondsLeft == nil }) {
			continue
		}
		plan, err := s.planCharEffect(ctx, c, charEffectInput{}, &playv1.AddCharacterEffectRequest{CatalogKey: key})
		if err != nil {
			return err
		}
		if _, err := s.insertCharEffect(ctx, c, c.session.CampaignID, plan, who.CharacterID, uuid.New().String(), nil); err != nil {
			return err
		}
	}
	return nil
}
