package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The caster of an effect in a combat (SRD 5.1, "Duration", Concentration): a spell held by concentration ends with it
// on every target, so an effect of an active cast names the combatant of its caster as its source while it is in the
// fight. The clock of the effect is its own.

// linkCasters runs when combatants join a combat: the effects with no source of the active casts of a character in the
// fight get its combatant as their source.
func linkCasters(ctx context.Context, c *combatTx) error {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	var ids []string
	for _, a := range cs {
		if backedByCharacter(a) {
			ids = append(ids, a.CharacterID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	casts, err := c.q.ListLiveSpellCastsOfCasters(ctx, ids)
	if err != nil {
		return fmt.Errorf("list the casters' casts: %w", err)
	}
	for _, r := range casts {
		who, ok := casterCombatantOf(cs, r.CasterID, r.SpellKey, r.Concentrating)
		if r.Status != castActive || !ok {
			continue
		}
		if err := c.q.SetCombatEffectsSource(ctx, playdb.SetCombatEffectsSourceParams{
			EncounterID: c.enc.ID, Source: who.ID, CastID: r.ID,
		}); err != nil {
			return fmt.Errorf("give the effects their caster: %w", err)
		}
	}
	return nil
}

// casterCombatantOf is the combatant of the character that is the source of a cast: the one that concentrates on the
// spell. A cast held by concentration has no other; any other cast takes the first combatant of its caster (the copies of
// an NPC share the character).
func casterCombatantOf(cs []playdb.Combatant, characterID, spellKey string, concentrating bool) (playdb.Combatant, bool) {
	mine := func(o playdb.Combatant) bool { return o.CharacterID == characterID && backedByCharacter(o) }
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return mine(o) && holdsConcentration(o, spellKey) })
	if i < 0 && !concentrating {
		i = slices.IndexFunc(cs, mine)
	}
	if i < 0 {
		return playdb.Combatant{}, false
	}
	return cs[i], true
}

// casterOfEffect is the combatant, among all of the fight, that is the source of an effect a character brings into it; nil
// with none. The combatants are read again for what they concentrate on (carryCasts).
func casterOfEffect(ctx context.Context, c *combatTx, all []playdb.Combatant, r playdb.CharacterEffect) (*playdb.Combatant, error) {
	if r.SourceCharacterID == nil {
		return nil, nil
	}
	casts, err := c.q.ListLiveSpellCastsOfCaster(ctx, *r.SourceCharacterID)
	if err != nil {
		return nil, fmt.Errorf("list the caster's casts: %w", err)
	}
	spell, concentrating := r.SourceKey, false
	if i := slices.IndexFunc(casts, func(cast playdb.SpellCast) bool { return cast.ID == r.GroupID }); i >= 0 {
		spell, concentrating = casts[i].SpellKey, casts[i].Concentrating
	}
	now, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	who, ok := casterCombatantOf(now, *r.SourceCharacterID, spell, concentrating)
	if !ok {
		return nil, nil
	}
	if i := slices.IndexFunc(all, func(o playdb.Combatant) bool { return o.ID == who.ID }); i >= 0 {
		return &all[i], nil
	}
	return nil, nil
}

// castGroupsOf says which effects with no source come from a cast, by their group: a player reads them as from a caster
// they do not see, the same as with that caster in the fight and unseen.
func (s *Service) castGroupsOf(ctx context.Context, states []playdb.CombatantState) (map[string]bool, error) {
	var groups []string
	for _, st := range states {
		if isEffect(st) && st.SourceID == nil && st.GroupID != nil && conv.OrZero(st.SourceKind) == "spell" {
			groups = append(groups, *st.GroupID)
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}
	ids, err := s.queries.ListSpellCastIDs(ctx, groups)
	if err != nil {
		return nil, fmt.Errorf("find the casts of the effects: %w", err)
	}
	out := make(map[string]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

// casterLeaves runs before the row of a combatant is deleted: the effects of its active casts on the others stay in the
// fight without a source. The concentration it carried goes back to the cast, so that coming in again carries it.
func casterLeaves(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	if !backedByCharacter(who) {
		return nil
	}
	casts, err := c.q.ListLiveSpellCastsOfCaster(ctx, who.CharacterID)
	if err != nil {
		return fmt.Errorf("list the caster's casts: %w", err)
	}
	for _, r := range casts {
		if r.Status != castActive {
			continue
		}
		if err := c.q.TakeSourceOffCombatEffects(ctx, playdb.TakeSourceOffCombatEffectsParams{Leaver: who.ID, CastID: r.ID}); err != nil {
			return fmt.Errorf("take the caster off the effects: %w", err)
		}
		if r.CarriedEncounterID == nil || *r.CarriedEncounterID != c.enc.ID || !holdsConcentration(who, r.SpellKey) {
			continue
		}
		if err := c.q.SetSpellCastConcentration(ctx, playdb.SetSpellCastConcentrationParams{ID: r.ID, Concentrating: true}); err != nil {
			return fmt.Errorf("give the concentration back: %w", err)
		}
		c.castsTold(r)
	}
	return nil
}
