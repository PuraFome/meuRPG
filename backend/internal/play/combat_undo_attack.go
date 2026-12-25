package play

import (
	"context"
	"fmt"

	"github.com/PuraFome/meuRPG/backend/internal/play/command"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// attackRolled: the action (or the reaction) comes back and the damage the hit
// opened goes away. A Bardic Inspiration die the roll used is held again, and the
// turn's melee hit mark is the one before the hit. The damage figures the attacker
// had chosen come back.
func (u *undoer) attackRolled(ctx context.Context, ev actionEvent) error {
	if err := u.protectionBack(ctx, ev); err != nil {
		return err
	}
	if err := u.parryBack(ctx, ev); err != nil {
		return err
	}
	if err := u.duplicatesBack(ctx, ev.Duplicate); err != nil {
		return err
	}
	if who, ok := u.find(ev.Actor); ok {
		if err := u.attackSpentBack(ctx, who, ev); err != nil {
			return err
		}
	}
	if err := u.figureBack(ctx, ev); err != nil { // a miss and a hit alike
		return err
	}
	if ev.OfferID != "" { // an opportunity attack: its offer waits again
		if err := offerWaits(ctx, u.c, ev.OfferID); err != nil {
			return err
		}
	}
	if ev.Pending != "" {
		if err := u.ridersBack(ctx, ev.Pending); err != nil { // the offer of a hit with no damage
			return err
		}
		if err := u.c.q.DeletePendingDamage(ctx, ev.Pending); err != nil {
			return fmt.Errorf("delete the pending damage: %w", err)
		}
		return u.groupEffectsBack(ctx, ev.Pending)
	}
	return nil
}

// attackSpentBack gives the attacker back what the attack spent: its economy and die, the d20's uses and Inspiration, the
// melee hit's effects and the piece of ammunition.
func (u *undoer) attackSpentBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	for _, back := range []func(context.Context, playdb.Combatant, actionEvent) error{u.attackerBack, u.rollSpentBack, u.meleeHitBack, u.ammunitionBack} {
		if err := back(ctx, who, ev); err != nil {
			return err
		}
	}
	return nil
}

// rollSpentBack gives back what the d20 itself used: the effects' uses and the Inspiration.
func (u *undoer) rollSpentBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.rollUsesBack(ctx, who, ev); err != nil {
		return err
	}
	return u.favorBack(ctx, who, ev)
}

// dieHeldAgain gives the combatant the Bardic Inspiration die the roll used.
func (u *undoer) dieHeldAgain(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if ev.Res == nil || ev.Res.Kind != resBardicUse {
		return nil
	}
	sides, expires := ev.Res.Sides, ev.Res.ExpiresRound
	if err := u.c.q.SetCombatantInspirationDie(ctx, playdb.SetCombatantInspirationDieParams{ID: who.ID, Sides: &sides, FromID: nilIfEmpty(ev.Res.FromID), ExpiresRound: &expires}); err != nil {
		return fmt.Errorf("hold the die again: %w", err)
	}
	return nil
}

// attackerBack gives the attacker what the roll spent: the die, the extra action,
// the action or the reaction.
func (u *undoer) attackerBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.orderBack(ctx, ev); err != nil {
		return err
	}
	if err := u.dieHeldAgain(ctx, who, ev); err != nil {
		return err
	}
	if ev.ExtraUsed {
		if err := u.giveExtraActionBack(ctx, who); err != nil {
			return err
		}
	}
	if err := u.limitBack(ctx, ev); err != nil {
		return err
	}
	if ev.SpendCost > 0 { // a legendary attack spent no action, attack or reaction of the creature's: only its cost
		return u.legendaryBack(ctx, ev)
	}
	if ev.AsReaction {
		if err := u.givenAttackBack(ctx, ev.Gave); err != nil {
			return err
		}
		return u.setEconomy(ctx, who, who.ActionUsed, who.BonusActionUsed, ev.ReactionBefore, who.Dashed)
	}
	bonus := who.BonusActionUsed
	if ev.AsBonus {
		bonus = ev.BonusBefore
	}
	if err := u.setEconomy(ctx, who, ev.ActionBefore, bonus, who.ReactionUsed, who.Dashed); err != nil {
		return err
	}
	return u.attackCounters(ctx, who, ev)
}

// givenAttackBack gives the warlock the action and the attack the familiar's attack took; a warlock who left the
// combat has nothing to get back.
func (u *undoer) givenAttackBack(ctx context.Context, g *command.Given) error {
	if g == nil {
		return nil
	}
	who, ok := u.find(g.Warlock)
	if !ok {
		return nil
	}
	if err := u.setEconomy(ctx, who, g.Action, who.BonusActionUsed, who.ReactionUsed, who.Dashed); err != nil {
		return err
	}
	if err := u.setAttacks(ctx, who, g.Attacks); err != nil {
		return err
	}
	return u.setAttackState(ctx, who, g.Key, who.BonusAttacksLeft)
}

// meleeHitBack puts back the melee hit mark the attack's hit replaced (none when the
// turn had none): only this hit's mark comes off, so an earlier hit of the same turn
// still opens the grapple maneuver. An attack written before its event kept the mark (no
// MeleeHit) leaves the mark as it is.
func (u *undoer) meleeHitBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if !ev.MeleeHit {
		return nil
	}
	if err := u.c.q.SetCombatantMeleeHitTurn(ctx, playdb.SetCombatantMeleeHitTurnParams{ID: who.ID, MeleeHitTurn: nilIfEmpty(ev.MeleeHitBefore)}); err != nil {
		return fmt.Errorf("put back the melee hit mark: %w", err)
	}
	return nil
}

// attackCounters puts back the attacks made, the attack of the action and the
// Flurry strikes left, and the running start.
func (u *undoer) attackCounters(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.setAttacks(ctx, who, ev.AttacksBefore); err != nil {
		return err
	}
	if err := u.setAttackState(ctx, who, ev.AttackKeyBefore, ev.FlurryBefore); err != nil {
		return err
	}
	return u.setRun(ctx, who, ev.RunBefore)
}
