package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A combatant's list of conditions is in the order of the SRD's list for every reader (RN-10).

// mustListConditions fails unless every reader of the combat lists Ana's conditions as given, each with its name beside it.
// The table screen lists no conditions.
func (z *effTable) mustListConditions(want []string) {
	z.t.Helper()
	names := map[string]string{"condition:blinded": "Cego", "condition:prone": "Derrubado", "condition:restrained": "Impedido", "condition:stunned": "Atordoado"}
	var wantNames []string
	for _, k := range want {
		wantNames = append(wantNames, names[k])
	}
	for reader, p := range z.readers() {
		list := z.encounterOf(p).GetCombatants()
		i := slices.IndexFunc(list, func(c *playv1.Combatant) bool { return c.GetLabel() == z.label["ana"] })
		if i < 0 {
			z.t.Fatalf("%s does not read Ana's combatant", reader)
		}
		if keys, ns := list[i].GetConditions(), list[i].GetConditionNamesPt(); !slices.Equal(keys, want) || !slices.Equal(ns, wantNames) {
			z.t.Errorf("%s reads %v %v, want %v %v", reader, keys, ns, want, wantNames)
		}
	}
}

func (z *effTable) encounterOf(p *person) *playv1.Encounter {
	z.t.Helper()
	return must(p.combat.GetEncounter(z.t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: z.campaign}))).GetEncounter()
}

func (z *effTable) markConditions(keys ...string) {
	z.t.Helper()
	must(z.master.combat.SetCombatantConditions(z.t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids["ana"], IdempotencyKey: newKey(), Conditions: &playv1.ConditionList{Keys: keys},
	})))
}

func TestRN10_TheConditionsOfACombatantAreListedInTheOrderOfTheSRD(t *testing.T) {
	z := newEffTable(t, false)
	z.markConditions("condition:stunned", "condition:blinded")
	z.mustListConditions([]string{"condition:blinded", "condition:stunned"})
	for name, p := range z.readers() {
		for _, r := range z.log(p).GetRounds() {
			for _, en := range r.GetEntries() {
				if c := en.GetConditions(); len(c) > 0 && !slices.IsSorted(c) {
					t.Errorf("%s reads the line's conditions %v", name, c)
				}
			}
		}
	}
}

// An effect for its target's player alone gives Impedido before the master marks Derrubado and another effect gives Impedido
// to all: every reader reads the two in one order, and who does not read the first effect reads the combat as without it.
func TestRN10_AnEarlierSourceOfAConditionDoesNotPlaceItInTheList(t *testing.T) {
	read := func(earlier bool) map[string]string {
		z := newEffTableWith(t, effOptions{fixedOrder: true})
		add := func(audience playv1.EffectAudience) {
			must(z.master.lasting.AddLastingEffect(t.Context(), rq(&playv1.AddLastingEffectRequest{
				CampaignId: z.campaign, EncounterId: z.enc.GetId(), IdempotencyKey: newKey(), CatalogKey: "condition:restrained", TargetIds: []string{z.ids["ana"]},
				Duration: &playv1.EffectDurationChoice{Kind: playv1.EffectDurationKind_EFFECT_DURATION_KIND_ROUNDS, Rounds: 10, AnchorCombatantId: z.ids["ana"]},
				Audience: audience,
			})))
		}
		if earlier {
			add(playv1.EffectAudience_EFFECT_AUDIENCE_OWNER)
		}
		z.markConditions("condition:restrained", "condition:prone")
		add(playv1.EffectAudience_EFFECT_AUDIENCE_ALL)
		z.mustListConditions([]string{"condition:prone", "condition:restrained"})
		return map[string]string{
			"caio":             z.sameWorld(effCounters.ReplaceAllString(jsonOf(z.encounterOf(z.caio)), "")),
			"the table screen": screenRevision.ReplaceAllString(z.sameWorld(jsonOf(z.screen())), ""),
		}
	}
	with, without := read(true), read(false)
	for reader, want := range without {
		if with[reader] != want {
			t.Errorf("%s reads %s, want %s", reader, with[reader], want)
		}
	}
}
