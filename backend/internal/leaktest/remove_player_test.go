package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master takes a creature it keeps hidden out of a running fight (#1662, RN-10): no player gets a line of it.
func TestAHiddenCreatureTheMasterRemovesGivesAPlayerNoLine(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, true)
	var hidden string
	for _, c := range w.encounterOf(w.master).GetCombatants() {
		if c.GetHidden() {
			hidden = c.GetId()
		}
	}
	before := plain(t, w.logOf(w.ana))
	must(w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: hidden, IdempotencyKey: newKey(),
	})))
	if after := plain(t, w.logOf(w.ana)); after != before {
		t.Errorf("Ana reads after the removal:\n%s\nwant what she read before:\n%s", after, before)
	}
}
