package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// spellCast: the slot and the economy come back, the concentration is as it was,
// and the pending damages the cast opened go away.
func (u *undoer) spellCast(ctx context.Context, ev actionEvent) error {
	who, ok := u.find(ev.Actor)
	if !ok {
		return nil
	}
	steps := []func(context.Context, playdb.Combatant, actionEvent) error{
		u.castCounters, u.castOrderBack, u.castDieBack, u.strokeBack, u.d20RerollBack, u.favorBack, u.castEffectsBack, u.castTeleportBack, u.castSpentBack, u.castConcentrationBack, u.castCreaturesBack, u.castRevealBack, u.castHitsBack, u.resistedBack, u.castQuietBack, u.castLimitBack,
	}
	for _, step := range steps {
		if err := step(ctx, who, ev); err != nil {
			return err
		}
	}
	return nil
}

// castCounters puts back the economy, the running start and the kinds of spell cast.
func (u *undoer) castCounters(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.setEconomy(ctx, who, ev.ActionBefore, ev.BonusBefore, ev.ReactionBefore, ev.DashedBefore); err != nil {
		return err
	}
	if err := u.setRun(ctx, who, ev.RunBefore); err != nil {
		return err
	}
	if ev.CreatureAct != nil { // a step of a Multiattack marked the action
		if err := u.setAttackState(ctx, who, ev.AttackKeyBefore, ev.FlurryBefore); err != nil {
			return err
		}
	}
	if err := u.c.q.SetCombatantSpellsCast(ctx, playdb.SetCombatantSpellsCastParams{ID: who.ID, SpellCast: ev.SpellCastBefore, BonusSpellCast: ev.BonusSpellBefore}); err != nil {
		return fmt.Errorf("put back the spells cast: %w", err)
	}
	return nil
}

// castOrderBack is orderBack as a step of the undo of a cast.
func (u *undoer) castOrderBack(ctx context.Context, _ playdb.Combatant, ev actionEvent) error {
	return u.orderBack(ctx, ev)
}

// castDieBack holds again the Bardic Inspiration die the spell attack used.
func (u *undoer) castDieBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if ev.Die == nil || ev.Die.Kind != resBardicUse {
		return nil
	}
	sides, expires := ev.Die.Sides, ev.Die.ExpiresRound
	var from *string
	if ev.Die.FromID != "" {
		from = &ev.Die.FromID
	}
	if err := u.c.q.SetCombatantInspirationDie(ctx, playdb.SetCombatantInspirationDieParams{ID: who.ID, Sides: &sides, FromID: from, ExpiresRound: &expires}); err != nil {
		return fmt.Errorf("hold the die again: %w", err)
	}
	return nil
}

// castEffectsBack takes away the effects the cast put on its targets and the mark of
// Hunter's Mark, and puts back the marks the cast took off.
func (u *undoer) castEffectsBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if ev.CastID != "" { // the area the cast kept on the map, and what the answers to it put on the players' characters
		if err := u.castZonesBack(ctx, ev.CastID); err != nil {
			return err
		}
	}
	if err := u.lastingBack(ctx, ev); err != nil {
		return err
	}
	if ev.Key == huntersMark { // the mark the cast put on its target
		if err := u.s.clearHuntersMark(ctx, u.c, who, nil); err != nil {
			return err
		}
	}
	return u.marksBack(ctx, ev.MarksBefore)
}

// lastingBack takes away the effects a cast or a use of a feature put on its targets.
func (u *undoer) lastingBack(ctx context.Context, ev actionEvent) error {
	if ev.Lasting == nil {
		return nil
	}
	return u.takeEffectsAway(ctx, ev.Lasting.Effects, ev.Lasting.Targets...)
}

// castZonesBack takes the zones of a cast away, with the questions they had open and the effects their answers added.
func (u *undoer) castZonesBack(ctx context.Context, castID string) error {
	u.c.zonesMoved = true // the zone may be a cloud: the fog looks again
	if err := u.s.closeCastZoneWindows(ctx, u.c, castID); err != nil {
		return err
	}
	if err := u.c.q.DeleteSpellZonesOfCast(ctx, playdb.DeleteSpellZonesOfCastParams{EncounterID: u.c.enc.ID, CastID: castID}); err != nil {
		return fmt.Errorf("take the spell zone of the cast away: %w", err)
	}
	return u.groupEffectsBack(ctx, castID)
}

// groupEffectsBack takes away the effects of a group: a cast's, which a player's answer to a zone of the cast added, or
// a hit's, by its pending damage.
func (u *undoer) groupEffectsBack(ctx context.Context, group string) error {
	rows, err := u.c.q.ListLastingEffects(ctx, u.c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	var who []string
	for _, st := range rows {
		if conv.OrZero(st.GroupID) != group {
			continue
		}
		if err := u.pooledBack(ctx, rows, st); err != nil {
			return err
		}
		if err := u.c.q.DeleteLastingEffect(ctx, st.ID); err != nil {
			return fmt.Errorf("take the effects of the group away: %w", err)
		}
		who = append(who, st.CombatantID)
	}
	return u.s.refreshCombatants(ctx, u.c, who...)
}

// pooledBack takes off the temporary hit points the row of a group taken away put there, unless a row of another
// group claims the pool.
func (u *undoer) pooledBack(ctx context.Context, rows []playdb.CombatantState, st playdb.CombatantState) error {
	claim := combat.TempHPClaim(effectModifiers(st))
	who, ok := u.find(st.CombatantID)
	if claim == 0 || !ok || slices.ContainsFunc(rows, func(o playdb.CombatantState) bool {
		return o.CombatantID == st.CombatantID && conv.OrZero(o.GroupID) != conv.OrZero(st.GroupID) && combat.TempHPClaim(effectModifiers(o)) > 0
	}) {
		return nil
	}
	return u.s.clearTempHP(ctx, u.c, who, claim)
}

// marksBack puts back, with their IDs and rounds, the Hunter's Marks a cast took off: the
// caster's mark that a new Hunter's Mark moved to another target, or that a new
// concentration ended. It runs after the cast's own mark is off, which takes every mark of
// the caster away. A mark whose target or caster left the combat stays off. A cast written
// before its event kept the marks has none, and the first target stays unmarked.
func (u *undoer) marksBack(ctx context.Context, marks []markState) error {
	for _, mk := range marks {
		if _, ok := u.find(mk.Target); !ok {
			continue
		}
		if _, ok := u.find(mk.Source); !ok {
			continue
		}
		if err := u.c.q.RestoreHuntersMark(ctx, playdb.RestoreHuntersMarkParams{
			ID: mk.ID, EncounterID: u.c.enc.ID, CombatantID: mk.Target, SourceID: &mk.Source, StartedRound: mk.Round, CreatedAt: mk.CreatedAt,
		}); err != nil {
			return fmt.Errorf("put the Hunter's Mark back: %w", err)
		}
	}
	return nil
}

// castSpentBack gives back what a cast spent: the sorcery points, the uses of the table's options and the slot or use of a granted spell (a player's through its vitals, an NPC's on its combatant).
func (u *undoer) castSpentBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.tableUsesBack(ctx, who, ev); err != nil {
		return err
	}
	if ev.Res != nil && ev.Res.Kind == resMetamagic && who.Kind == kindPlayer {
		v, err := u.s.spendResource(ctx, u.c, who.CharacterID, rules.SorceryPointsKey, -ev.Res.Spent)
		if err != nil {
			return err
		}
		u.keep(v)
	}
	if ev.GrantUse != "" {
		if who.Kind == kindPlayer {
			if err := u.spendResourcesBack(ctx, who, ev.GrantUse, max(ev.GrantCost, 1)); err != nil {
				return err
			}
		} else if err := u.s.bumpUsed(ctx, u.c, who, usedResource+ev.GrantUse, -max(ev.GrantCost, 1)); err != nil { // an NPC's use is counted on the combatant
			return err
		}
	}
	return u.castSlotBack(ctx, who, ev)
}

// castSlotBack gives back the slot a cast spent, a player's through its vitals, an NPC's on its combatant.
func (u *undoer) castSlotBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if ev.Slot == nil || ev.Readied.released() { // the slot of a readied spell's release was spent at Ready: its undo keeps it spent
		return nil
	}
	if who.Kind == kindPlayer {
		return u.spendSlotBack(ctx, who, *ev.Slot)
	}
	if !ev.SlotCounted { // an NPC's cast that did not count its slot has none to give back
		return nil
	}
	return u.s.giveBackNPCSlot(ctx, u.c, who, *ev.Slot)
}

// castConcentrationBack puts back the spell the caster concentrated on before.
func (u *undoer) castConcentrationBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if !ev.Concentrate {
		return nil
	}
	var before *string
	if ev.ConcBefore != "" {
		before = &ev.ConcBefore
	}
	if err := u.c.q.SetCombatantConcentration(ctx, playdb.SetCombatantConcentrationParams{ID: who.ID, ConcentrationSpell: before}); err != nil {
		return fmt.Errorf("put back the concentration: %w", err)
	}
	return nil
}

// castCreaturesBack: the creatures the cast made go away, and the ones it dismissed
// (the old concentration's) are back with their group's initiative (MR-037).
func (u *undoer) castCreaturesBack(ctx context.Context, _ playdb.Combatant, ev actionEvent) error {
	if len(ev.Created) > 0 {
		if err := u.s.removeCreatureCombatants(ctx, u.c, ev.Created); err != nil {
			return err
		}
	}
	if len(ev.Dismissed) > 0 {
		return u.s.rejoinCreatures(ctx, u.c, ev.Dismissed, ev.Unseated)
	}
	return nil
}

// castRevealBack: the question the cast left the master goes away, and the creatures
// it revealed are hidden again: the spell never happened (their line is the players'
// no more while they are hidden).
func (u *undoer) castRevealBack(ctx context.Context, _ playdb.Combatant, ev actionEvent) error {
	if ev.PendingReveal != "" {
		if err := u.c.q.DeleteHiddenReveal(ctx, ev.PendingReveal); err != nil {
			return fmt.Errorf("drop the hidden reveal: %w", err)
		}
	}
	for _, id := range ev.revealedIDs() {
		if target, ok := u.find(id); ok {
			if err := u.c.q.SetCombatantHidden(ctx, playdb.SetCombatantHiddenParams{ID: target.ID, Hidden: true}); err != nil {
				return fmt.Errorf("hide the combatant again: %w", err)
			}
		}
	}
	return nil
}

// castHitsBack deletes the pending damages the cast opened and puts back what a
// spell that read hit points changed at once.
func (u *undoer) castHitsBack(ctx context.Context, _ playdb.Combatant, ev actionEvent) error {
	for _, h := range slices.Backward(ev.Hits) { // the rays took duplicates one by one
		if err := u.duplicatesBack(ctx, h.Duplicate); err != nil {
			return err
		}
	}
	for _, h := range ev.Hits {
		if err := putPushedBack(ctx, u.c, h.Pushed); err != nil {
			return err
		}
		if err := u.deleteHitPendings(ctx, h); err != nil {
			return err
		}
		if err := u.castHitTargetBack(ctx, h); err != nil {
			return err
		}
	}
	return nil
}

// castHitTargetBack puts back what the cast changed in the target at once: a spell that read hit points
// changed its hit points, death saves and conditions; a creature's action gave it a condition.
func (u *undoer) castHitTargetBack(ctx context.Context, h castHit) error {
	target, ok := u.find(h.Target)
	if ok && h.Feared != "" { // the source of fear the hit added goes with it
		kept := slices.DeleteFunc(readConditionSources(target.ConditionSources), func(cs conditionSource) bool { return cs == conditionSource{Condition: frightened, SourceID: h.Feared} })
		if err := setConditionSources(ctx, u.c, &target, kept); err != nil {
			return err
		}
	}
	switch {
	case ok && (h.Fx != "" || h.Restore != nil): // an effect's temporary hit points leave no Fx
		return u.castTargetBack(ctx, target, h)
	case ok && h.CondSet:
		return u.setConditionsBack(ctx, target.ID, h.CondBefore)
	}
	return nil
}

// deleteHitPendings deletes the pending damages the cast opened for a target.
func (u *undoer) deleteHitPendings(ctx context.Context, h castHit) error {
	for _, id := range append([]string{h.Pending}, h.More...) {
		if id == "" {
			continue
		}
		if err := u.c.q.DeletePendingDamage(ctx, id); err != nil {
			return fmt.Errorf("delete the pending damage: %w", err)
		}
		if err := u.groupEffectsBack(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// castTargetBack puts back a target's hit points, maximum, death saves and conditions.
func (u *undoer) castTargetBack(ctx context.Context, target playdb.Combatant, h castHit) error {
	if h.BonusBefore != nil && !holdsHP(target) { // Ajuda's bonus, before the hit points the bonus bounds
		if _, _, err := u.s.vitals.SetHitPointsMaxBonus(ctx, u.c.tx, u.c.session.CampaignID, target.CharacterID, *h.BonusBefore); err != nil {
			return err
		}
	}
	if h.Restore != nil {
		if err := u.putHitPoints(ctx, target, *h.Restore); err != nil {
			return err
		}
	}
	if err := u.claimsBack(ctx, h.Claims); err != nil {
		return err
	}
	if h.MaxBefore != nil && holdsHP(target) { // after the hit points, which are the lower ones
		if err := u.c.q.SetCombatantHitPointsMax(ctx, playdb.SetCombatantHitPointsMaxParams{ID: target.ID, HpMax: h.MaxBefore, HpMaxBonus: conv.OrZero(h.BonusBefore)}); err != nil {
			return fmt.Errorf("put back the maximum hit points: %w", err)
		}
	}
	if err := u.setDeath(ctx, target, h.DeathBefore); err != nil {
		return err
	}
	if h.CondSet {
		return u.setConditionsBack(ctx, target.ID, h.CondBefore)
	}
	return nil
}

// claimsBack puts back the temp_hp claims a cast took over from the older effects.
func (u *undoer) claimsBack(ctx context.Context, claims []claimBack) error {
	for _, cl := range claims {
		if err := u.c.q.SetLastingEffectModifiers(ctx, playdb.SetLastingEffectModifiersParams{ID: cl.ID, Modifiers: cl.Mods}); err != nil {
			return fmt.Errorf("put back the claim of an effect: %w", err)
		}
	}
	return nil
}
