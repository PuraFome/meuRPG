package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/effecttext"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// A condition that lasts more than a minute, or until a cure, outlives the fight (RN-39). The fight notes it among the
// condition's sources; at its end, or when the combatant leaves, it becomes an effect of the character, which the master
// ends. Petrified needs no note: only magic ends it.

const conditionPetrified = "condition:petrified"

// noteLasting notes on the combatant that the condition it has outlives the fight, when it does. It says whether it added
// the note.
func noteLasting(ctx context.Context, c *combatTx, combatantID, key string, outlasts bool) (bool, error) {
	if !outlasts {
		return false, nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return false, err
	}
	who, ok := combatantByID(cs, combatantID)
	note := conditionSource{Condition: key, Lasts: true}
	sources := readConditionSources(who.ConditionSources)
	if !ok || !slices.Contains(who.OwnConditions, key) || slices.Contains(sources, note) {
		return false, nil
	}
	return true, setConditionSources(ctx, c, &who, append(sources, note))
}

// noteTrapLasting notes the conditions of a firing that outlive the fight, and keeps in the event which ones it noted.
func noteTrapLasting(ctx context.Context, c *combatTx, effect *rulesv1.TrapEffect, cc *trapCaughtEvent) error {
	for _, tc := range append(slices.Clone(effect.GetConditions()), effect.GetSave().GetOnFail().GetCondition()) {
		if !slices.Contains(cc.Conditions, tc.GetConditionKey()) {
			continue
		}
		added, err := noteLasting(ctx, c, cc.Target, tc.GetConditionKey(), rules.Outlasts(tc.GetDurationPt()))
		if err != nil {
			return err
		}
		if added {
			cc.Lasts = append(cc.Lasts, tc.GetConditionKey())
		}
	}
	return nil
}

// dropLasting forgets the notes of the conditions gone says.
func dropLasting(ctx context.Context, c *combatTx, who *playdb.Combatant, gone func(string) bool) error {
	sources := readConditionSources(who.ConditionSources)
	keep := slices.DeleteFunc(slices.Clone(sources), func(cs conditionSource) bool { return cs.Lasts && gone(cs.Condition) })
	if len(keep) == len(sources) {
		return nil
	}
	return setConditionSources(ctx, c, who, keep)
}

func setConditionSources(ctx context.Context, c *combatTx, who *playdb.Combatant, sources []conditionSource) error {
	raw := mustJSON(append([]conditionSource{}, sources...))
	if err := c.q.SetCombatantConditionSources(ctx, playdb.SetCombatantConditionSourcesParams{ID: who.ID, ConditionSources: raw}); err != nil {
		return fmt.Errorf("set the sources of the conditions: %w", err)
	}
	who.ConditionSources = raw
	return nil
}

// keepLastingConditions gives the character of a combatant that keeps its effects one effect for each condition it has
// that outlives the fight, unless it has one of that condition already. The master ends it: nothing counts its time.
func (s *Service) keepLastingConditions(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	sources := readConditionSources(who.ConditionSources)
	keys := slices.DeleteFunc(slices.Clone(who.OwnConditions), func(k string) bool {
		return k != conditionPetrified && !slices.Contains(sources, conditionSource{Condition: k, Lasts: true})
	})
	if len(keys) == 0 {
		return nil
	}
	has, err := c.q.ListCharacterEffects(ctx, []string{who.CharacterID})
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if slices.ContainsFunc(has, func(e playdb.CharacterEffect) bool { return e.SourceKey == key }) {
			continue
		}
		info, _ := content.ConditionInfo(key)
		masterOnly, audience := effecttext.StoredAudience(info.Visibility)
		row, err := c.q.InsertCharacterEffect(ctx, playdb.InsertCharacterEffectParams{
			CampaignID: c.session.CampaignID, CharacterID: who.CharacterID, GroupID: uuid.New().String(), SourceKey: key,
			SourceKind: "master", ConditionKeys: []string{key}, Modifiers: []byte("[]"), DurationKind: rules.EffectDurationUntilDismissed,
			PlayerVisible: !masterOnly, Audience: audience, CreatedAt: c.now,
		})
		if err != nil {
			return fmt.Errorf("keep the condition on the character: %w", err)
		}
		c.news().effectsTold(row)
	}
	return nil
}
