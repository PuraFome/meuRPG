package play

import (
	"context"
	"fmt"
	"slices"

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
		if r.Status != castActive {
			continue
		}
		if err := c.q.SetCombatEffectsSource(ctx, playdb.SetCombatEffectsSourceParams{
			EncounterID: c.enc.ID, Source: casterCombatantOf(cs, r).ID, CastID: r.ID,
		}); err != nil {
			return fmt.Errorf("give the effects their caster: %w", err)
		}
	}
	return nil
}

// casterCombatantOf is the combatant that is the source of a cast: the one that concentrates on its spell, else the
// first of its caster (the copies of an NPC share the character). cs has one of its caster.
func casterCombatantOf(cs []playdb.Combatant, r playdb.SpellCast) playdb.Combatant {
	mine := func(o playdb.Combatant) bool { return o.CharacterID == r.CasterID && backedByCharacter(o) }
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return mine(o) && holdsConcentration(o, r.SpellKey) })
	if i < 0 {
		i = slices.IndexFunc(cs, mine)
	}
	return cs[i]
}

// casterLeaves runs before the row of a combatant is deleted: the effects of its active casts on the others stay in the
// fight without a source. In a combat in setup, the concentration it carried goes back to the cast, so that coming in
// again carries it.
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
		if c.enc.Status != statusSetup || r.CarriedEncounterID == nil || *r.CarriedEncounterID != c.enc.ID || !holdsConcentration(who, r.SpellKey) {
			continue
		}
		if err := c.q.SetSpellCastConcentration(ctx, playdb.SetSpellCastConcentrationParams{ID: r.ID, Concentrating: true}); err != nil {
			return fmt.Errorf("give the concentration back: %w", err)
		}
		c.castsTold(r)
	}
	return nil
}
