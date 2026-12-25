package play

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// locate finds the combatant that acts, as the caller sees the fog, and the options it has.
func (f *takeActionFlow) locate(ctx context.Context) error {
	cs, err := listCombatants(ctx, f.c)
	if err != nil {
		return err
	}
	f.v = f.c.viewer(f.m, cs)                      // the fog: an NPC the player does not see is not found
	f.out.v = f.c.viewer(heldViewer(ctx, f.m), cs) // what the answer reads is the answerer's
	if f.who, err = findCombatant(cs, f.call.combatantID, f.v); err != nil {
		return err
	}
	if err := f.v.mayMove(cs, f.who); err != nil { // the rider's player acts for a controlled mount too
		return err
	}
	if f.who.ActsOnOwnerBonus { // none of these actions is its own, with Haste's either (#874)
		return f.s.mustNotBeLimited(ctx, f.c, f.who, "")
	}
	if f.opts, err = f.s.optionsOf(ctx, f.c.tx, f.m.CampaignID, f.who); err != nil {
		return err
	}
	// A controlled mount that carries a rider takes Dash, Disengage and Dodge; a reaction is no action and stays free.
	if f.isReaction() {
		return nil
	}
	return mountLimit(cs, f.who, f.call.actionKey)
}

// isReaction says the action asked for is a feature action of the reaction economy.
func (f *takeActionFlow) isReaction() bool {
	return slices.ContainsFunc(f.opts.GetFeatureActions(), func(a *rulesv1.ActionOption) bool {
		return a.GetAction().GetKey() == f.call.actionKey && a.GetAction().GetEconomy() == rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION
	})
}

// choose finds the action among the standard or feature actions the combatant has, and refuses the ones
// that have a call of their own.
func (f *takeActionFlow) choose() error {
	key := f.call.actionKey
	if wildShapeFeature(key) {
		// It needs the beast: AssumeWildShape takes it (MR-037).
		return connect.NewError(connect.CodeInvalidArgument, errors.New("the Wild Shape action is taken with AssumeWildShape"))
	}
	if slices.Contains(resourceFlowActions, key) {
		// They need a target or a number of points: UseLayOnHands, CreateSpellSlot,
		// ConvertSpellSlot and GiveBardicInspiration take them.
		return connect.NewError(connect.CodeInvalidArgument, errors.New("this action is taken with the resource service"))
	}
	// A feature action is a class or subclass feature's or a race trait's (the goblin's
	// Fuga Ágil, from the table's content).
	f.feature = strings.HasPrefix(key, "feature:") || strings.HasPrefix(key, "trait:") || strings.HasPrefix(key, "feat:") || strings.HasPrefix(key, "background-feature:") || strings.HasPrefix(key, "option:") || strings.HasPrefix(key, "classfeature:")
	list := f.opts.GetStandardActions()
	if f.feature {
		list = f.opts.GetFeatureActions()
	}
	i := slices.IndexFunc(list, func(a *rulesv1.ActionOption) bool { return a.GetAction().GetKey() == key })
	if i < 0 {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("action_key is not one of the standard or feature actions"))
	}
	f.action = list[i]
	if f.action.GetViaUseFeature() {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("use UseFeature"))
	}
	if key == contestrule.ActionHide || key == contestrule.ActionHelp {
		return errHideOrHelp()
	}
	f.economy = f.action.GetAction().GetEconomy()
	return nil
}

// errHideOrHelp refuses Hide and Help, which are taken with the contest calls.
func errHideOrHelp() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New("Hide and Help have their own calls: ContestService.Hide and ContestService.Help"))
}

// mayTake checks that the combatant may take the action now: its turn (or its reaction), the extra action it
// asks for, and the economy it has left.
func (f *takeActionFlow) mayTake(ctx context.Context) error {
	// A reaction is taken off turn, when its trigger happens; everything else
	// on the combatant's turn.
	if f.feature && f.economy == rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION {
		if err := f.s.mustReactNowOrOnTurn(ctx, f.c, f.who); err != nil {
			return err
		}
	} else if err := f.s.mustBeOnTurn(ctx, f.c, f.who); err != nil {
		return err
	}
	key := f.call.actionKey
	if f.feature {
		key = ""
	}
	if err := f.s.mustBeDirected(ctx, f.c, f.v, f.who, key); err != nil {
		return err
	}
	if f.call.useExtra {
		if err := f.mayUseExtra(ctx); err != nil {
			return err
		}
	}
	if !f.action.GetEnabled() && !f.call.useExtra {
		if err := f.c.takeEconomy(f.v, f.who.ID, f.disabledError()); err != nil {
			return err
		}
		return f.refusedAnyway(ctx)
	}
	return nil
}

// refusedAnyway is what refuses the master too, checked before the question: a Slow Fall with no fall, a healing aimed at
// the dead, a slot the sheet has none free of and a spent resource.
func (f *takeActionFlow) refusedAnyway(ctx context.Context) error {
	if f.call.actionKey == slowFallAction {
		if _, err := f.s.waitingFall(ctx, f.c, f.who); err != nil {
			return err
		}
	}
	healed := []string{f.call.healTarget}
	for _, h := range f.call.preserveLife {
		healed = append(healed, h.target)
	}
	cs, err := listCombatants(ctx, f.c)
	if err != nil {
		return err
	}
	cs = slices.DeleteFunc(cs, func(c playdb.Combatant) bool { return !slices.Contains(healed, c.ID) })
	if err := cmp.Or(f.s.refuseTheDead(ctx, f.c, cs), f.noFreeSlot(ctx)); err != nil {
		return err
	}
	return f.s.spentUses(ctx, f.c, f.who, f.action.GetAction().GetResourceKey(), f.action.GetUsesLeft(), f.action.GetAction().GetCost())
}

// mayUseExtra checks the extra action: it takes a standard action, the combatant has it and may spend it on
// this one.
func (f *takeActionFlow) mayUseExtra(ctx context.Context) error {
	if f.feature {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_EXTRA_ACTION_UNAVAILABLE, "the extra action takes a standard action")
	}
	return f.s.mustHaveExtraAction(ctx, f.c, f.who, f.call.actionKey)
}

// disabledError is the refusal of an action the options show disabled: a feature's own reason, or the
// action used.
func (f *takeActionFlow) disabledError() error {
	if f.feature {
		return featureError(f.action.GetReason(), f.v.master)
	}
	return spentActionError(f.action, f.v.master)
}

// spentActionError is the refusal of a standard action the options show disabled. The master is asked about the action
// used and nothing else.
func spentActionError(option *rulesv1.ActionOption, master bool) error {
	if master && option.GetReason().GetCode() != rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED {
		return nil
	}
	return errActionUsed()
}

// featureError is the failed_precondition for a reason a feature action is
// disabled with. A spent economy is refused to whoever asks, and combatTx.takeEconomy
// warns the master instead; a spent resource stops him too (he corrects the uses), and
// the use once a turn and the Attack action first pass for him.
func featureError(r *rulesv1.DisabledReason, master bool) error {
	switch r.GetCode() {
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ACTION_USED:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED, "the action of this turn is used")
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_BONUS_ACTION_USED:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_BONUS_ACTION_USED, "the bonus action of this turn is used")
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_REACTION_USED:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_USED, "the reaction is used")
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ALREADY_USED_THIS_TURN:
		if !master {
			return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ALREADY_USED_THIS_TURN, "already used in this turn")
		}
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_ATTACK_ACTION_FIRST:
		if !master {
			return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ATTACK_ACTION_FIRST, "Flurry of Blows comes after the Attack action")
		}
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_NO_USES:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NO_USES, "no uses left",
			func(b *playv1.EncounterBlocked) { b.Recharge = r.GetRecharge() })
	case rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_NO_VALID_TARGET:
		return errFeatureTarget(nil)
	}
	return nil
}

// spentUses refuses a spent resource, which a spent economy hides and no confirmation goes past. After takeEconomy.
func (s *Service) spentUses(ctx context.Context, c *combatTx, who playdb.Combatant, resource string, left, cost int32) (err error) {
	if resource == "" || left >= max(cost, 1) {
		return nil
	}
	if who.Kind == kindPlayer { // the spend that cannot be made says when the uses come back
		_, err = s.spendResource(ctx, c, who.CharacterID, resource, max(cost, 1))
	}
	return cmp.Or(err, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NO_USES, "no uses left"))
}
