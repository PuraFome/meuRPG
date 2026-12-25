package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A request for a better roll mode in a combat without a map (RN-10, RN-25): what refuses it, and the request that
// is taken, say nothing of a hidden creature beside the caster, compared with the same fight without it there.
func TestTheRefusalOfARollModeRequestTellsNothingOfAHiddenCreatureBeside(t *testing.T) {
	play := func(t *testing.T, hiddenBeside bool) map[string]string {
		t.Helper()
		f := newBesideCaster(t, hiddenBeside)
		ask := func(to string, d playv1.AttackDistance, mode playv1.RollMode) (*playv1.RequestRollModeResponse, error) {
			res, err := f.ana.combat.RequestRollMode(t.Context(), rq(&playv1.RequestRollModeRequest{
				CampaignId: f.campaign, EncounterId: f.encounter.GetId(), AttackerId: f.caster, TargetId: to, AttackKey: f.crossbow,
				IdempotencyKey: newKey(), RollMode: mode, Reason: "vantagem", Distance: d,
			}))
			if err != nil {
				return nil, err
			}
			return res.Msg, nil
		}
		refusals := map[string]string{}
		for what, d := range map[string]playv1.AttackDistance{
			"beside of one that is not": playv1.AttackDistance_ATTACK_DISTANCE_BESIDE,
			"beyond":                    playv1.AttackDistance_ATTACK_DISTANCE_BEYOND,
			"a distance that is none":   99,
		} {
			_, err := ask(f.seen, d, playv1.RollMode_ROLL_MODE_ADVANTAGE)
			refusals[what] = f.refusal(t, "a request "+what, err)
		}
		_, err := ask(f.hidden, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH, playv1.RollMode_ROLL_MODE_ADVANTAGE)
		refusals["the hidden creature"] = f.refusal(t, "a request at the hidden creature", err)

		res, err := ask(f.seen, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH, playv1.RollMode_ROLL_MODE_ADVANTAGE)
		if err != nil {
			t.Fatalf("the request: %v", err)
		}
		requireHolds(t, f.ana.name, "her request", jsonOf(res), []string{`"rollModeRequests":`})
		requireClean(t, f.ana.name, "her request", jsonOf(res), f.needles)
		f.othersReadNothing(t)
		return refusals
	}
	var with, without map[string]string
	t.Run("with the hidden creature beside", func(t *testing.T) { with = play(t, true) })
	t.Run("without", func(t *testing.T) { without = play(t, false) })
	for what, text := range without {
		if with[what] != text {
			t.Errorf("the refusal of %s is %q with the hidden creature beside, %q without", what, with[what], text)
		}
	}
}
