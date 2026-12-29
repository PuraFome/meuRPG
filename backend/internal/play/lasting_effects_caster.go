package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

// The caster of an effect in a combat (SRD 5.1, "Duration", Concentration): a spell held by concentration ends with it
// on every target, so an effect of an active cast names the combatant of its caster as its source while it is in the
// fight. The clock of the effect is its own.

// fightCasts is one read of a fight for the casters of its effects: the combatants, with what they concentrate on, and the
// live casts of their characters.
type fightCasts struct {
	cs    []playdb.Combatant
	casts []playdb.SpellCast
}

func castsOfFight(ctx context.Context, c *combatTx) (fightCasts, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return fightCasts{}, err
	}
	var ids []string
	for _, a := range cs {
		if backedByCharacter(a) {
			ids = append(ids, a.CharacterID)
		}
	}
	casts, err := c.q.ListLiveSpellCastsOfCasters(ctx, ids)
	if err != nil {
		return fightCasts{}, fmt.Errorf("list the casters' casts: %w", err)
	}
	return fightCasts{cs, casts}, nil
}

// linkCasters runs when combatants join a combat: the effects with no source of the active casts of a character in the
// fight get its combatant as their source. It reads the fight itself: an effect that came in may have ended a concentration.
func linkCasters(ctx context.Context, c *combatTx) error {
	f, err := castsOfFight(ctx, c)
	if err != nil {
		return err
	}
	for _, r := range f.casts {
		who, ok := casterCombatantOf(f.cs, r.CasterID, r.SpellKey, r.Concentrating)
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

// sourceOf is the combatant of the fight that is the source of an effect a character brings into it; nil with
// none. An effect whose group is no cast is read by its own source key.
func (f fightCasts) sourceOf(r playdb.CharacterEffect) *playdb.Combatant {
	if r.SourceCharacterID == nil {
		return nil
	}
	spell, concentrating := r.SourceKey, false
	if i := slices.IndexFunc(f.casts, func(cast playdb.SpellCast) bool { return cast.ID == r.GroupID && cast.CasterID == *r.SourceCharacterID }); i >= 0 {
		spell, concentrating = f.casts[i].SpellKey, f.casts[i].Concentrating
	}
	if who, ok := casterCombatantOf(f.cs, *r.SourceCharacterID, spell, concentrating); ok {
		return &who
	}
	return nil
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

// letGo runs before anybody's turn in a removal. The areas of who leaves end first, so their hold is off it when it goes
// home (leaveFight, before its row and the effects on it are deleted); then what it put on the others is ended or freed,
// and it is out of play until its row goes.
func (s *Service) letGo(ctx context.Context, c *combatTx, cs, gone, leaving []playdb.Combatant) error {
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	for _, who := range leaving {
		for _, z := range owned(zs, who.ID) {
			if err := s.releaseArea(ctx, c, z); err != nil {
				return err
			}
		}
	}
	if err := s.leaveFight(ctx, c, cs, gone, leaving[0]); err != nil {
		return err
	}
	for _, who := range leaving {
		if err := s.freeWhatItPut(ctx, c, who); err != nil {
			return err
		}
		out := playdb.SetCombatantDeathSavesParams{ID: who.ID, DeathSuccesses: who.DeathSuccesses, DeathFailures: who.DeathFailures, DeathSaveRolled: who.DeathSaveRolled, Defeated: true}
		if err := c.q.SetCombatantDeathSaves(ctx, out); err != nil { // the row alone: the character has not fallen
			return fmt.Errorf("take who leaves out of play: %w", err)
		}
	}
	return nil
}

// releaseArea ends an area of who leaves: it lets go of whoever it held and closes the saves it asks.
func (s *Service) releaseArea(ctx context.Context, c *combatTx, z *zone) error {
	c.zoneChanged(z)
	var err error
	if z.def.RestrainKey != "" {
		z.members = &zonedef.Members{} // it holds nobody, so every save it asks closes too
		err = s.releaseFrom(ctx, c, z)
	} else {
		err = s.closeZoneSaves(ctx, c, endLeftArea, func(t windowTrigger) bool { return t.Zone == z.row.ID })
	}
	if err != nil {
		return err
	}
	if err := c.q.DeleteSpellZone(ctx, z.row.ID); err != nil {
		return fmt.Errorf("end the area of who leaves: %w", err)
	}
	return nil
}

// freeWhatItPut frees or ends what the leaver put on the others (FreeCombatEffects says which is which). Running it again,
// as the row goes, frees what the end of an effect left with the leaver as its source (Haste's lethargy).
func (s *Service) freeWhatItPut(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	var character *string // of a creature, or of none: no cast of its own is running
	if backedByCharacter(who) {
		character = &who.CharacterID
	}
	if err := c.q.FreeCombatEffects(ctx, playdb.FreeCombatEffectsParams{
		EncounterID: c.enc.ID, Leaver: who.ID, CasterID: character, Keeps: who.Kind == kindPlayer,
	}); err != nil {
		return fmt.Errorf("take the source off the effects: %w", err)
	}
	cs, rows, err := listWithEffects(ctx, c)
	if err != nil {
		return err
	}
	return s.endEffectRows(ctx, c, cs, slices.DeleteFunc(rows, func(st playdb.CombatantState) bool {
		return st.CombatantID == who.ID || conv.OrZero(st.SourceID) != who.ID && conv.OrZero(st.EndsCombatantID) != who.ID
	}), endCasterLeft)
}

// readsEveryCaster says the viewer reads who cast an effect, or that nobody in the fight did: the master alone.
func (v combatViewer) readsEveryCaster() bool { return v.master }
