package leaktest

import (
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The line of an effect added, changed or ended (RN-10): a player who does not see its caster reads it as the line of an
// effect with no source, naming nobody; one who sees the caster reads the name.

// castFrom casts the key on the targets from the caster ("" for an effect with no source) and returns the effect's id.
func (z *effTable) castFrom(key, caster string, targets []string, rounds int32) string {
	z.t.Helper()
	z.clear()
	var ids []string
	for _, s := range targets {
		ids = append(ids, z.ids[s])
	}
	must(z.master.lasting.AddLastingEffect(z.t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CatalogKey: key, TargetIds: ids, CasterId: z.ids[caster],
		Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: rounds, AnchorCombatantId: z.ids["ana"]},
		Audience: playv1.EffectAudience_EFFECT_AUDIENCE_ALL,
	})))
	held := must(z.master.lasting.ListLastingEffects(z.t.Context(), rq(&playv1.ListLastingEffectsRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId()}))).GetEffects()
	if len(held) == 0 {
		z.t.Fatalf("cast from %q on %v made no effect", caster, targets)
	}
	return held[0].GetId()
}

// casterLine brings about one kind of line of an effect of the caster's on Ana's character.
type casterLine struct {
	name   string
	change playv1.CombatLogEffectChange
	act    func(z *effTable, caster string)
}

var casterLines = []casterLine{
	{"added", effAdded, func(z *effTable, caster string) {
		z.mark()
		z.castFrom("spell:longstrider", caster, []string{"ana"}, 10)
	}},
	{"duration changed", effChanged, func(z *effTable, caster string) {
		id := z.castFrom("spell:longstrider", caster, []string{"ana"}, 10)
		z.mark()
		must(z.master.lasting.ChangeLastingEffectDuration(z.t.Context(), rq(&playv1.ChangeLastingEffectDurationRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id,
			Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 5, AnchorCombatantId: z.ids["ana"]},
		})))
	}},
	{"ended when its time runs out", effEnded, func(z *effTable, caster string) {
		z.castFrom("spell:longstrider", caster, []string{"ana"}, 1)
		z.mark()
		z.untilEnded()
	}},
	{"ended by the master", effEnded, func(z *effTable, caster string) {
		id := z.castFrom("spell:longstrider", caster, []string{"ana"}, 10)
		z.mark()
		must(z.master.lasting.EndLastingEffect(z.t.Context(), rq(&playv1.EndLastingEffectRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), EffectId: id, Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
		})))
	}},
}

// wantSameLines fails unless the person's new lines of the change are the ones given, and there is one at least.
func (z *effTable) wantSameLines(name string, p *person, change playv1.CombatLogEffectChange, want []*playv1.CombatLogEntry) {
	z.t.Helper()
	got := z.entriesOf(p, change)
	if len(got) == 0 || len(got) != len(want) {
		z.t.Fatalf("%s reads %d lines, want %d and one at least", name, len(got), len(want))
	}
	for i := range got {
		if !proto.Equal(got[i], want[i]) {
			z.t.Errorf("%s reads %v, want %v", name, got[i], want[i])
		}
	}
}

// NPC C stands in the closed room, which no character sees; hidden by the master it is unseen too.
func TestRN10_TheLineOfAnEffectOfAnUnseenCasterReadsAsOneWithNoSource(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		for _, k := range casterLines {
			t.Run(k.name+map[bool]string{true: ", caster hidden", false: ", caster in the fog"}[hidden], func(t *testing.T) {
				z := newEffTable(t, false)
				if hidden {
					must(z.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["C"], IdempotencyKey: newKey(), Hidden: true})))
				}
				readers := map[string]*person{"ana": z.ana, "caio": z.caio}
				want := map[string][]*playv1.CombatLogEntry{}
				k.act(z, "")
				for name, p := range readers {
					want[name] = z.entriesOf(p, k.change)
				}
				z.clear()
				k.act(z, "C")
				for name, p := range readers {
					z.wantSameLines(name, p, k.change, want[name])
				}
			})
		}
	}
}

// Caio sees NPC B, so he reads its name on the line; Ana does not. The line stays when B leaves the combat, naming nobody.
func TestRN10_ASeenCasterIsNamedAndItsLineStaysWhenItLeaves(t *testing.T) {
	z := newEffTable(t, false)
	z.mark()
	z.castFrom("spell:longstrider", "B", []string{"ana"}, 10)
	for name, want := range map[string]string{"ana": "", "caio": z.label["B"]} {
		got := z.entriesOf(z.readers()[name], effAdded)
		if len(got) != 1 || got[0].GetActorLabel() != want {
			t.Errorf("%s reads %v, want one line with the actor %q", name, got, want)
		}
	}
	must(z.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["B"], IdempotencyKey: newKey()})))
	for name, p := range map[string]*person{"ana": z.ana, "caio": z.caio} {
		got := z.entriesOf(p, effAdded)
		if len(got) != 1 || got[0].GetActorId() != "" || got[0].GetActorLabel() != "" {
			t.Errorf("after B left, %s reads %v, want the line with no actor", name, got)
		}
	}
}

// An effect the caster's concentration holds ends with it: the players have the line, with no actor.
func TestRN10_TheEndOfAnUnseenCastersConcentrationNamesNobody(t *testing.T) {
	z := newEffTable(t, false)
	z.castFrom("spell:bless", "C", []string{"ana"}, 10)
	z.mark()
	must(z.master.combat.EndConcentration(t.Context(), rq(&playv1.EndConcentrationRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["C"], IdempotencyKey: newKey()})))
	for name, p := range map[string]*person{"ana": z.ana, "caio": z.caio} {
		got := z.entriesOf(p, effEnded)
		if len(got) != 1 || got[0].GetActorId() != "" || got[0].GetActorLabel() != "" {
			t.Errorf("%s reads %v, want one line with no actor", name, got)
		}
	}
}
