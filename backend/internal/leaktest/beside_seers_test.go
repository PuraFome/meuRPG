package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An enemy beside the shooter counts by its own senses (RN-10, RN-25): the player of an invisible caster beside a bat,
// hidden or not, reads "Outra fonte" and never the reason that rests on what the bat perceives.
func TestTheSensesOfAnEnemyBesideTheShooterAreNotNamed(t *testing.T) {
	for name, hidden := range map[string]bool{"a bat she sees": false, "a hidden bat": true} {
		t.Run(name, func(t *testing.T) { playBesideSeer(t, hidden) })
	}
}

func playBesideSeer(t *testing.T, hidden bool) {
	t.Helper()
	f := newBesideCaster(t, false)
	added := must(f.master.combat.AddMonsters(t.Context(), rq(&playv1.AddMonstersRequest{
		CampaignId: f.campaign, EncounterId: f.encounter.GetId(), IdempotencyKey: newKey(), CreatureKey: "monster:giant-bat", Count: 1, Hidden: &hidden, Name: "Morcego",
	})))
	bat := added.GetCombatantIds()[0]
	f.markBeside(f.caster, bat)
	must(f.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CombatantId: f.caster, IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: []string{"condition:invisible"}},
	})))
	opts := f.options(t, f.ana)
	if hidden {
		requireClean(t, f.ana.name, "her turn options", jsonOf(opts), append(slices.Clone(f.needles), bat, "Morcego"))
	}
	kinds := sourceKindsOn(opts, f.crossbow, f.seen)
	if !slices.Contains(kinds, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_OTHER_SOURCE) ||
		slices.Contains(kinds, playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HOSTILE_NEARBY) {
		t.Errorf("her sources = %v, want one other source and no reason naming the enemy beside", kinds)
	}
}

// sourceKindsOn are the kinds of the sources the options give the attack against the target.
func sourceKindsOn(opts *playv1.GetTurnOptionsResponse, attackKey, target string) []playv1.AdvantageSourceKind {
	var out []playv1.AdvantageSourceKind
	for _, list := range opts.GetAttackTargets() {
		if list.GetAttackKey() != attackKey {
			continue
		}
		for _, tg := range list.GetTargets() {
			if tg.GetCombatantId() != target {
				continue
			}
			for _, s := range tg.GetSources() {
				out = append(out, s.GetKind())
			}
		}
	}
	return out
}
