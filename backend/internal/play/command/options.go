package command

import (
	"slices"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// DisableAll disables every option with the reason: nothing can be done off
// turn, outside a running combat or by a combatant that is out.
func DisableAll(o *rulesv1.TurnOptions, code rulesv1.DisabledReasonCode) {
	reason := func() *rulesv1.DisabledReason { return &rulesv1.DisabledReason{Code: code} }
	for _, a := range o.GetAttacks() {
		a.Enabled, a.Reason = false, reason()
	}
	for _, sp := range o.GetSpells() {
		sp.Enabled, sp.Reason = false, reason()
	}
	for _, a := range slices.Concat(o.GetStandardActions(), o.GetFeatureActions()) {
		a.Enabled, a.Reason = false, reason()
	}
}

// GateReason is the reason a gate code gives for a disabled option, nil when the combatant can act.
func GateReason(code rulesv1.DisabledReasonCode) *rulesv1.DisabledReason {
	if code == rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_UNSPECIFIED {
		return nil
	}
	return &rulesv1.DisabledReason{Code: code}
}
