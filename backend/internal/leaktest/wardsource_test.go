package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The ward against a creature's type (SRD 5.1, Protection from Evil and Good, RN-10): that the attacker is of one of its
// kinds is the master's to know. The master reads the ward as the source of the disadvantage; no player and no table
// screen reads the kind of source or its sentence.

func TestTheWardBehindARollIsTheMastersAlone(t *testing.T) {
	rt := newRollsTable(t)
	w, m := rt.world, rt.master
	rt.buildRows()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the table: %v", r)
		}
	}()
	for _, n := range []string{"ADVANTAGE_SOURCE_KIND_TARGET_WARD", "Proteção contra o Bem e o Mal: desvantagem"} {
		w.secrets.add(&canary{needle: n, kind: "ward-source"})
	}
	must(m.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: w.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: "spell:protection-from-evil-and-good",
		TargetIds: []string{rt.ids[labelToren]}, CasterId: rt.ids[labelToren],
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: rt.ids[labelToren]},
	})))
	rt.toTurn("Esqueleto")
	key := rt.optionsOf(m, "Esqueleto").GetAttackTargets()[0].GetAttackKey()
	if got := rt.targetOf(m, "Esqueleto", key, labelToren).GetSources(); !hasSource(got, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_TARGET_WARD) {
		t.Fatalf("the master reads %v, want the ward (the positive control)", got)
	}
	rt.mustAttack(m, "Esqueleto", key, labelToren, []int32{5, 6}, nil)
	rt.ask(t, "an attack on a warded creature")
}
