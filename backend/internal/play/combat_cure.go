package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/conditions"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A cure ends every source of the condition it cures, an effect that gives it too.

// endCured is the reason of an effect a cure ended, beside those of lasting_effects.go.
const endCured = "cured"

// endEffectsGiving ends the effects on target that give any of keys, and returns the target as their end left it.
func (s *Service) endEffectsGiving(ctx context.Context, c *combatTx, target playdb.Combatant, keys []string, reason string) (playdb.Combatant, error) {
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return target, fmt.Errorf("list the effects: %w", err)
	}
	rows = slices.DeleteFunc(rows, func(st playdb.CombatantState) bool {
		return st.CombatantID != target.ID || !givesAny(st.ConditionKeys, keys)
	})
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return target, err
	}
	if err := s.endEffectRows(ctx, c, cs, rows, reason); err != nil {
		return target, err
	}
	return asNow(ctx, c, target)
}

// givesAny says one of an effect's conditions is one of keys.
func givesAny(given, keys []string) bool {
	return slices.ContainsFunc(given, func(k string) bool { return slices.Contains(keys, k) })
}

// cureConditions takes keys off target with every source of them: the effects, the concentration of one that held
// nobody else, and what gives them by itself.
func (s *Service) cureConditions(ctx context.Context, c *combatTx, target playdb.Combatant, keys ...string) error {
	mark := len(c.endedEffects)
	now, err := s.endEffectsGiving(ctx, c, target, keys, endCured)
	if err != nil {
		return err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	for _, st := range c.endedEffects[mark:] {
		if !st.Concentration {
			continue
		}
		if err := s.releaseEmptyConcentration(ctx, c, cs, conv.OrZero(st.SourceID), conv.OrZero(st.SourceKey), []string{st.CombatantID}); err != nil {
			return err
		}
	}
	return writeConditions(ctx, c, &now, conditions.Without(now.Conditions, keys), nil, keys)
}

// cureInFight is cureOutside's part in the running combat: what the character has of keys there goes, with every source.
func (s *Service) cureInFight(ctx context.Context, c *combatTx, characterID string, keys []string) error {
	fight, who, err := s.fightOf(ctx, c, characterID)
	if err != nil || who.ID == "" || !givesAny(who.Conditions, keys) {
		return err
	}
	if err := s.cureConditions(ctx, fight, who, keys...); err != nil {
		return err
	}
	if err := touch(ctx, fight); err != nil {
		return err
	}
	s.tellEncounterAfter(c.news(), c.session.CampaignID, who.EncounterID)
	return s.settleAndTell(ctx, fight)
}

// cureOutside is a cure cast out of a combat: what the character has of keys in the running one goes, and so do the
// effects on it that give any of them, and a concentration cast that is left holding nobody.
func (s *Service) cureOutside(ctx context.Context, c *combatTx, characterID string, keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	if err := s.cureInFight(ctx, c, characterID, keys); err != nil {
		return err
	}
	rows, err := c.q.ListCharacterEffects(ctx, []string{characterID})
	if err != nil {
		return fmt.Errorf("list the character's effects: %w", err)
	}
	for _, r := range rows {
		if !givesAny(r.ConditionKeys, keys) {
			continue
		}
		if _, err := s.endOneCharacterEffect(ctx, c, r); err != nil {
			return err
		}
		if r.Concentration {
			if err := s.closeEmptyCast(ctx, c, r.GroupID); err != nil {
				return err
			}
		}
	}
	return nil
}
