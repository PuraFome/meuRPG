// Package mount holds the turn options of a mount that carries a rider (SRD 5.1, "Mounted Combat"): over plain values, the rows
// it disables and the ones its driver does not read.
package mount

import (
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// LimitText is the reason the options give for an action of a mount that carries a rider.
const LimitText = "A montaria que leva alguém só pode usar Disparada, Desengajar ou Esquivar."

// ForDriver is Limit for the player who directs the mount without owning it: only the three actions and the economy.
func ForDriver(res *playv1.GetTurnOptionsResponse, o *rulesv1.TurnOptions, keep func(*rulesv1.ActionOption) bool, riderDown bool) {
	o.Attacks, o.Spells, o.FeatureActions = nil, nil, nil
	o.StandardActions = slices.DeleteFunc(o.StandardActions, func(a *rulesv1.ActionOption) bool { return !keep(a) })
	res.AttackTargets, res.SpellTargets, res.ResourceTargets, res.FeatureTargets = nil, nil, nil, nil
	res.ContestAttackOptions, res.ManeuverDice, res.ExtraAction = nil, nil, nil
	// What is left is the mount's economy and the three actions: the dice of its pending damage, the rolls of its contests, its notes and
	// its jumps are the master's (RN-20).
	res.PendingDamages, res.ContestState, res.EffectNotes, o.Jumps = nil, nil, nil, nil
	if riderDown {
		for _, a := range o.GetStandardActions() {
			a.Enabled, a.Reason = false, &rulesv1.DisabledReason{Code: rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_COMBATANT_DOWN}
		}
	}
}

// Limit shows the turn options of a mount that carries a rider as it takes them: the rows keep says are the mount's stay as they
// were, and every other row is disabled with LimitText (the kept ones too, for a rider that is down, to its player).
func Limit(res *playv1.GetTurnOptionsResponse, o *rulesv1.TurnOptions, keep func(*rulesv1.ActionOption) bool, riderDown bool) {
	no := func() *rulesv1.DisabledReason {
		return &rulesv1.DisabledReason{TextPt: LimitText, TextMasterPt: LimitText}
	}
	for _, a := range o.GetAttacks() {
		a.Enabled, a.Reason = false, no()
	}
	for _, sp := range o.GetSpells() {
		sp.Enabled, sp.Reason = false, no()
	}
	for _, a := range slices.Concat(o.GetStandardActions(), o.GetFeatureActions()) {
		switch {
		case !keep(a):
			a.Enabled, a.Reason = false, no()
		case riderDown: // the rider directs the three actions, and it is down
			a.Enabled, a.Reason = false, &rulesv1.DisabledReason{Code: rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_COMBATANT_DOWN}
		}
	}
	for _, co := range res.GetContestAttackOptions() {
		co.Enabled, co.Reason = false, no()
	}
	for _, a := range res.GetContestState().GetHideActions() {
		a.Enabled, a.Reason = false, no()
	}
	if h := res.GetContestState().GetHelpAction(); h != nil {
		h.Enabled, h.Reason = false, no()
	}
}
