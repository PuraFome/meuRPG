package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// A poison that lasts longer than the fight stays on its character (RN-39), and another player learns no more of it
// after the fight than during it: an owner-only condition is neither named nor keyed (RN-10).
func TestAKeptPoisonReachesNoOtherPlayer(t *testing.T) {
	w := newWorld(t)
	w.reactionFight()
	toren := w.combatant(w.toren)
	for _, needle := range []string{"condition:poisoned", "Envenenado"} {
		w.secrets.add(&canary{needle: needle, kind: "owner-only-condition", readers: names([]*person{w.caio})})
	}
	must(w.master.combat.SetCombatantConditions(w.t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: toren.GetId(), IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{"condition:poisoned"}},
	})))
	if _, err := w.pool.Exec(w.t.Context(), `UPDATE combatants SET condition_sources = '[{"condition":"condition:poisoned","lasts":true}]' WHERE id = $1`, toren.GetId()); err != nil {
		t.Fatalf("tell how long the poison lasts: %v", err)
	}
	must(w.master.combat.EndEncounter(w.t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	list := func(p *person) reply {
		return p.call(playv1connect.LastingEffectServiceListCharacterEffectsProcedure, &playv1.ListCharacterEffectsRequest{CampaignId: w.campaign})
	}
	// The combat has ended, and an ended combat has no fog (RN-20): its boss is everyone's to read.
	ended := []string{"boss-name", "combatant-id"}
	for _, r := range append(w.reads(w.ana), list(w.ana)) {
		for _, f := range w.inspect(w.ana, r, ended) {
			t.Errorf("%s: %s", w.ana.name, f)
		}
	}
	// The positive control: Caio, the owner, reads it.
	if own := list(w.caio); !bytes.Contains(own.body, []byte("Envenenado")) {
		t.Error("the owner's list does not hold the poison: the needle is unreachable")
	}
}
