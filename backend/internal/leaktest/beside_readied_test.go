package leaktest

import (
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The release of a readied spell and of a readied shot in a combat without a map (RN-10, RN-25), with a hidden
// creature beside the one who readied: the answer and its refusals say nothing of the creature, compared with the
// same fight without it there.
func TestTheReleaseOfAReadiedAttackTellsNothingOfAHiddenCreatureBeside(t *testing.T) {
	for name, kind := range map[string]playv1.ReadiedKind{
		"a readied spell": playv1.ReadiedKind_READIED_KIND_SPELL,
		"a readied shot":  playv1.ReadiedKind_READIED_KIND_ATTACK,
	} {
		t.Run(name, func(t *testing.T) {
			var with, without map[string]string
			t.Run("with the hidden creature beside", func(t *testing.T) { with = releaseReadied(t, kind, true) })
			t.Run("without", func(t *testing.T) { without = releaseReadied(t, kind, false) })
			for what, text := range without {
				if with[what] != text {
					t.Errorf("the refusal of %s is %q with the hidden creature beside, %q without", what, with[what], text)
				}
			}
		})
	}
}

// releaseReadied readies, fires and uses the action, and returns what refused the releases that are not allowed.
func releaseReadied(t *testing.T, kind playv1.ReadiedKind, hiddenBeside bool) map[string]string {
	t.Helper()
	f := newBesideCaster(t, hiddenBeside)
	ctx := t.Context()
	ready := &playv1.ReadyActionRequest{
		CampaignId: f.campaign, EncounterId: f.encounter.GetId(), CombatantId: f.caster, IdempotencyKey: newKey(), TriggerText: "quando ele se mexer", Kind: kind,
	}
	if kind == playv1.ReadiedKind_READIED_KIND_SPELL {
		ready.SpellKey, ready.SlotLevel = "spell:guiding-bolt", 1
	} else {
		ready.ActionKey, ready.TargetCombatantId = f.crossbow, f.seen
	}
	readied := must(f.ana.ready.ReadyAction(ctx, rq(ready))).GetEncounter()
	row := f.combatantOf(readied, f.pens.GetId()).GetReadied().GetId()
	f.endTurnOf(f.combatant(f.pens))
	must(f.master.ready.FireReadied(ctx, rq(&playv1.FireReadiedRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId(), ReadiedId: row, IdempotencyKey: newKey()})))
	windows := f.ana.currentEncounter(f.world).GetReactionWindows()
	if len(windows) != 1 {
		t.Fatalf("Ana has %d windows, want the readied one", len(windows))
	}
	use := func(to string, d playv1.AttackDistance) (*playv1.AnswerReactionResponse, error) {
		req := &playv1.AnswerReactionRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId(), WindowId: windows[0].GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_USE, IdempotencyKey: newKey()}
		if kind == playv1.ReadiedKind_READIED_KIND_SPELL {
			req.Targets = []*playv1.SpellTarget{{CombatantId: to, Distance: d}}
		} else {
			req.CreatureIds, req.Distance = []string{to}, d
		}
		res, err := f.ana.combat.AnswerReaction(ctx, rq(req))
		if err != nil {
			return nil, err
		}
		return res.Msg, nil
	}
	refusals := map[string]string{}
	for what, d := range map[string]playv1.AttackDistance{
		"beside of one that is not": playv1.AttackDistance_ATTACK_DISTANCE_BESIDE,
		"a distance that is none":   99,
	} {
		_, err := use(f.seen, d)
		refusals[what] = f.refusal(t, "a release "+what, err)
	}
	_, err := use(f.hidden, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH)
	refusals["at the hidden creature"] = f.refusal(t, "a release at the hidden creature", err)

	res, err := use(f.seen, playv1.AttackDistance_ATTACK_DISTANCE_IN_REACH)
	if err != nil {
		t.Fatalf("the release: %v", err)
	}
	requireClean(t, f.ana.name, "her release", jsonOf(res), f.needles)
	f.othersReadNothing(t)
	// The release answers with the combat alone, and her log keeps no source of a roll mode: the two d20 of the
	// disadvantage are what show that the hidden creature counted, and the control of the comparison.
	log := jsonOf(must(f.ana.combat.ListCombatLog(ctx, rq(&playv1.ListCombatLogRequest{CampaignId: f.campaign, EncounterId: f.encounter.GetId()}))))
	requireHolds(t, f.ana.name, "her log", log, []string{`"attackRoll":`})
	if two := strings.Contains(log, `"diceCount":2`); two != hiddenBeside {
		t.Errorf("her log shows two d20: %v, want %v: %s", two, hiddenBeside, log)
	}
	return refusals
}
