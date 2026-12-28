package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The effects the bearer's own attack or cast ends (rules.EffectDef.EndsOn: Invisibility, SRD 5.1). The bearer's
// row alone goes; the caster stops concentrating when the casting holds nobody any more.

// endOnAction ends the effects on who that act ends. A who with no combatant ID is a character out of a combat.
func (s *Service) endOnAction(ctx context.Context, c *combatTx, who playdb.Combatant, act string) error {
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return err
	}
	ends := func(key string) bool {
		def, ok := s.effectDef(content, key)
		return ok && slices.Contains(def.EndsOn, act)
	}
	if who.ID == "" {
		return s.endOnActionOutside(ctx, c, who.CharacterID, ends)
	}
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	rows = slices.DeleteFunc(rows, func(st playdb.CombatantState) bool {
		return st.CombatantID != who.ID || !ends(conv.OrZero(st.SourceKey))
	})
	if len(rows) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	if err := s.endEffectRows(ctx, c, cs, rows, endUsed); err != nil {
		return err
	}
	for _, st := range rows {
		if err := s.releaseEmptyConcentration(ctx, c, cs, st); err != nil {
			return err
		}
	}
	return nil
}

// endOnSpellCast ends what casting a spell ends on who, on a road where the cast may be a feature's summon
// (featureSummon): that one spends a use of its own, is no spell and ends nothing. The reactions and Revivify in a
// combat are always spells and call endOnAction.
func (s *Service) endOnSpellCast(ctx context.Context, c *combatTx, who playdb.Combatant, featureSummon bool) error {
	if featureSummon {
		return nil
	}
	return s.endOnAction(ctx, c, who, rules.EndsOnCast)
}

// releaseEmptyConcentration has the caster of an ended row stop concentrating on it when its casting holds nobody
// any more, and notes it for the undo (endedConcentrations); cs is marked, so a casting is released once. The casting's
// other targets keep it (loseConcentration would end them too).
func (s *Service) releaseEmptyConcentration(ctx context.Context, c *combatTx, cs []playdb.Combatant, st playdb.CombatantState) error {
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool {
		return o.ID == conv.OrZero(st.SourceID) && holdsConcentration(o, conv.OrZero(st.SourceKey))
	})
	if !st.Concentration || i < 0 {
		return nil
	}
	held, err := castingHoldsAnyone(ctx, c, conv.OrZero(st.GroupID))
	if err != nil || held {
		return err
	}
	if err := c.q.SetCombatantConcentration(ctx, playdb.SetCombatantConcentrationParams{ID: cs[i].ID}); err != nil {
		return fmt.Errorf("end the concentration: %w", err)
	}
	c.endedConcentrations = append(c.endedConcentrations, endedConcentration{Combatant: cs[i].ID, Spell: *cs[i].ConcentrationSpell})
	cs[i].ConcentrationSpell = nil
	return nil
}

// castingHoldsAnyone says whether a casting still has a target, in a combat or out of one.
func castingHoldsAnyone(ctx context.Context, c *combatTx, group string) (bool, error) {
	inFight, err := c.q.ListCombatEffectsOfGroup(ctx, &group)
	if err != nil {
		return false, fmt.Errorf("list the effects of a cast in the combats: %w", err)
	}
	outside, err := c.q.ListCharacterEffectsOfCampaign(ctx, c.session.CampaignID)
	if err != nil {
		return false, fmt.Errorf("list the characters' effects: %w", err)
	}
	return len(inFight) > 0 || slices.ContainsFunc(outside, func(r playdb.CharacterEffect) bool { return r.GroupID == group }), nil
}

// endOnActionOutside is endOnAction for a character out of a combat: its rows go, and the cast that held one
// with nobody left, under concentration, ends.
func (s *Service) endOnActionOutside(ctx context.Context, c *combatTx, characterID string, ends func(string) bool) error {
	rows, err := c.q.ListCharacterEffects(ctx, []string{characterID})
	if err != nil {
		return fmt.Errorf("list the character's effects: %w", err)
	}
	for _, r := range rows {
		if !ends(r.SourceKey) {
			continue
		}
		if err := c.q.DeleteCharacterEffect(ctx, r.ID); err != nil {
			return fmt.Errorf("end the effect: %w", err)
		}
		c.news().effectsTold(r)
		if !r.Concentration {
			continue
		}
		if err := s.closeEmptyCast(ctx, c, r.GroupID); err != nil {
			return err
		}
	}
	return nil
}

// closeEmptyCast ends the concentration cast of the group when it holds nobody any more.
func (s *Service) closeEmptyCast(ctx context.Context, c *combatTx, group string) error {
	held, err := castingHoldsAnyone(ctx, c, group)
	if err != nil || held {
		return err
	}
	cast, err := c.q.GetSpellCast(ctx, playdb.GetSpellCastParams{ID: group, CampaignID: c.session.CampaignID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the cast: %w", err)
	}
	if cast.Status != castActive || !cast.Concentrating {
		return nil
	}
	_, _, _, err = s.closeCast(ctx, c, cast, castEnded, endConcentration)
	return err
}

// refreshedConditions gives the combatants the conditions the effects leave on them now. A cast that ended an
// effect holds copies read before it, and a condition list written back from such a copy would turn the ended
// condition into one marked by hand. Nothing else of the copies changes: the cast goes on as it was read.
func (f *castFlow) refreshedConditions(ctx context.Context, who []playdb.Combatant) error {
	if len(f.c.endedEffects) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, f.c)
	if err != nil {
		return err
	}
	for i, w := range who {
		if now, ok := combatantByID(cs, w.ID); ok {
			who[i].Conditions, who[i].EffectConditions, who[i].OwnConditions = now.Conditions, now.EffectConditions, now.OwnConditions
		}
	}
	return nil
}

// endOnCast ends what casting a spell ends on the caster. The release of a readied spell casts nothing: it was
// cast at Ready.
func (f *castFlow) endOnCast(ctx context.Context) error {
	if f.readied != nil {
		return nil
	}
	return f.s.endOnSpellCast(ctx, f.c, f.caster, f.sp.FeatureSummon)
}

// casting is the rows of one casting of an effect: they share a group and a source key.
type casting struct {
	key, group string
	rows       []playdb.CombatantState
}

// castingsOf groups rows by casting, in the order of their first rows; apart gives each creature its own group.
func castingsOf(rows []playdb.CombatantState, apart bool) []*casting {
	var castings []*casting
	for _, st := range rows {
		i := slices.IndexFunc(castings, func(k *casting) bool {
			return k.group == conv.OrZero(st.GroupID) && k.key == conv.OrZero(st.SourceKey) && (!apart || k.rows[0].CombatantID == st.CombatantID)
		})
		if i < 0 {
			castings = append(castings, &casting{key: conv.OrZero(st.SourceKey), group: conv.OrZero(st.GroupID)})
			i = len(castings) - 1
		}
		castings[i].rows = append(castings[i].rows, st)
	}
	return castings
}

// releaseUnheld ends the caster's concentration on a spell that holds only who fails its save or is hit (SRD 5.1: Hold
// Person, Ray of Enfeeblement) once it has no effect and no window of the cast is open.
func (s *Service) releaseUnheld(ctx context.Context, c *combatTx, casterID, key string) error {
	cs, rows, err := combatantsAndEffects(ctx, c)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == casterID && holdsConcentration(o, key) })
	if i < 0 || slices.ContainsFunc(rows, func(st playdb.CombatantState) bool {
		return st.Concentration && conv.OrZero(st.SourceID) == casterID && conv.OrZero(st.SourceKey) == key
	}) {
		return nil
	}
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return err
	}
	if def, ok := content.CombatSpellEffect(key); !ok || (def.Applies != "failed_save" && def.Applies != "hit") {
		return nil // the app does not know whom such a spell holds
	}
	open, err := openWindowsOf(ctx, c)
	if err != nil || slices.ContainsFunc(open, func(w playdb.ReactionWindow) bool {
		t := windowTriggerOf(w)
		return t.Actor == casterID && t.Key == key
	}) {
		return err
	}
	return s.breakConcentration(ctx, c, &cs[i], nil)
}

// combatantsAndEffects reads the combatants of the combat and the effects on them, as they are now.
func combatantsAndEffects(ctx context.Context, c *combatTx) (cs []playdb.Combatant, rows []playdb.CombatantState, err error) {
	if cs, err = listCombatants(ctx, c); err == nil {
		rows, err = c.q.ListLastingEffects(ctx, c.enc.ID)
	}
	return cs, rows, err
}
