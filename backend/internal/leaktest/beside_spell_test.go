package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A spell that rolls to hit, cast in a combat without a map with a hidden creature beside the caster (RN-10, RN-25):
// its targets by distance, its answer and its refusals say nothing of the creature, compared with the same fight
// where it does not stand beside her.
func TestASpellAttackWithAHiddenCreatureBesideTellsNothingOfIt(t *testing.T) {
	type told struct {
		targets  []string
		refusals map[string]string
	}
	play := func(t *testing.T, hiddenBeside bool) told {
		t.Helper()
		f := newBesideCaster(t, hiddenBeside)
		ctx := t.Context()
		var out told
		opts := f.options(t, f.ana)
		text := jsonOf(opts)
		requireHolds(t, f.ana.name, "her turn options", text, []string{`"distances":`, `"atDistance":`})
		requireClean(t, f.ana.name, "her turn options", text, f.needles)
		unnamedSource(t, f.ana.name, "her turn options", text, hiddenBeside)
		for _, list := range opts.GetSpellTargets() {
			if list.GetSpellKey() != "spell:guiding-bolt" {
				continue
			}
			for _, d := range list.GetDistances() {
				out.targets = append(out.targets, d.GetDistance().String())
			}
			for _, tg := range list.GetTargets() {
				distances := ""
				for _, at := range tg.GetAtDistance() {
					distances += " " + at.GetDistance().String()
				}
				out.targets = append(out.targets, tg.GetLabel()+distances)
			}
		}
		if len(out.targets) == 0 {
			t.Fatalf("Guiding Bolt lists no target by distance: %s", text)
		}

		cast := func(to string, d playv1.AttackDistance) (*playv1.CastSpellResponse, error) {
			res, err := f.ana.combat.CastSpell(ctx, rq(&playv1.CastSpellRequest{
				CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CasterId: f.caster, SpellKey: "spell:guiding-bolt", Slot: &playv1.SpellSlot{Level: 1},
				Targets: []*playv1.SpellTarget{{CombatantId: to, Distance: d}}, IdempotencyKey: newKey(), Roll: &playv1.CastSpellRequest_RollInApp{RollInApp: true},
			}))
			if err != nil {
				return nil, err
			}
			return res.Msg, nil
		}
		shot := func(d playv1.AttackDistance) error {
			_, err := f.ana.combat.RollAttack(ctx, rq(&playv1.RollAttackRequest{
				CampaignId: f.campaign, EncounterId: f.encounter.GetId(), AttackerId: f.caster, AttackKey: f.crossbow, TargetId: f.seen, IdempotencyKey: newKey(),
				Roll: &playv1.RollAttackRequest_RollInApp{RollInApp: true}, Distance: d,
			}))
			return err
		}
		out.refusals = map[string]string{}
		refused := func(what string, err error) { out.refusals[what] = f.refusal(t, what, err) }
		for what, d := range map[string]playv1.AttackDistance{
			"beside of one that is not": playv1.AttackDistance_ATTACK_DISTANCE_BESIDE,
			"beyond":                    playv1.AttackDistance_ATTACK_DISTANCE_BEYOND,
			"a distance that is none":   99,
		} {
			_, err := cast(f.seen, d)
			refused("a cast "+what, err)
			refused("a shot "+what, shot(d))
		}
		_, err := cast(f.hidden, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH)
		refused("a cast at the hidden creature", err)

		res, err := cast(f.seen, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH)
		if err != nil {
			t.Fatalf("the cast: %v", err)
		}
		requireClean(t, f.ana.name, "her cast", jsonOf(res), f.needles)
		unnamedSource(t, f.ana.name, "her cast", jsonOf(res), hiddenBeside)
		f.othersReadNothing(t)
		return out
	}
	var with, without told
	t.Run("with the hidden creature beside", func(t *testing.T) { with = play(t, true) })
	t.Run("without", func(t *testing.T) { without = play(t, false) })
	if !slices.Equal(with.targets, without.targets) {
		t.Errorf("the targets by distance differ: %v with the hidden creature beside, %v without", with.targets, without.targets)
	}
	for what, text := range without.refusals {
		if with.refusals[what] != text {
			t.Errorf("the refusal of %s is %q with the hidden creature beside, %q without", what, with.refusals[what], text)
		}
	}
}
