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

// The earlier lines of a creature of the master that he takes out leave the players' log, as before (#1662, RN-10): only the
// lines of a player's character keep their name.
func TestTheEarlierLinesOfACreatureTheMasterRemovesLeaveAPlayersLog(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, false)
	var id string
	for _, c := range w.encounterOf(w.ana).GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC {
			id = c.GetId()
		}
	}
	must(w.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(), Conditions: &playv1.ConditionList{Keys: []string{"condition:prone"}},
	})))
	names := func() (n int) {
		for _, l := range w.logOfPerson(w.ana) {
			if l.GetActorId() == id || l.GetTargetId() == id {
				n++
			}
		}
		return n
	}
	if names() == 0 {
		t.Fatal("Ana reads no line of the creature: the row checks nothing")
	}
	must(w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(),
	})))
	if n := names(); n != 0 {
		t.Errorf("Ana still reads %d lines of the creature", n)
	}
}
