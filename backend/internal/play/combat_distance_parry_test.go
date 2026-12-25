package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A weapon thrown from in reach is a ranged attack, which no Parry answers; from beside it is a melee
// one (RN-25).
func TestDistance_ParryAnswersAThrownWeaponOnlyFromBeside(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		distance playv1.AttackDistance
		parried  bool
	}{
		"from in reach": {distance: farInReach},
		"from beside":   {distance: farBeside, parried: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newCastersGear(t, 3, "", []string{battleaxe, daggerKey, shortbowKey})
			e := a.monsterSetup(t, true)
			a.h.roller.queue(1)
			a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.CreatureKey, r.Count = knightKey, 1 })
			for _, label := range []string{knight, "Goblin"} {
				if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
					CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(),
				})); err != nil {
					t.Fatalf("SetCombatantHidden(%s) error = %v", label, err)
				}
			}
			e = a.begin(t, e)
			res := a.mustAttack(t, a.caio, e, "Toren", daggerKey, knight, far(tc.distance, d20(knightHit)))
			if got := res.GetRoll().GetOutcome() == playv1.AttackOutcome_ATTACK_OUTCOME_MISS; got != tc.parried {
				t.Errorf("the roll's outcome = %v, parried %v; want %v", res.GetRoll().GetOutcome(), got, tc.parried)
			}
			if got := a.reactionUsedBy(t, knight); got != tc.parried {
				t.Errorf("the Knight's reaction spent = %v, want %v", got, tc.parried)
			}
		})
	}
}
