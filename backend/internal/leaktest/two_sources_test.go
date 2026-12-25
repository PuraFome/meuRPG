package leaktest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A condition with two sources, one of them an effect the master hides (RN-10): the players read it as if the hidden
// effect were not there while the other source holds, and as the hidden effect alone leaves it once that source ends.

const sharedCondition = "condition:prone"

// markShrub has the master set the conditions of the Arbusto.
func (rt *rollsTable) markShrub(conditions ...string) {
	must(rt.master.combat.SetCombatantConditions(rt.t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids["Arbusto"], IdempotencyKey: newKey(),
		Conditions: &playv1.ConditionList{Keys: conditions},
	})))
}

// hideOnShrub adds to the Arbusto an effect that gives the condition and that the players do not read.
func (rt *rollsTable) hideOnShrub() string {
	return must(rt.master.lasting.AddLastingEffect(rt.t.Context(), rq(&playv1.AddLastingEffectRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), CatalogKey: sharedCondition,
		TargetIds: []string{rt.ids["Arbusto"]}, PlayerVisible: new(false),
	}))).GetEffects()[0].GetId()
}

func (rt *rollsTable) endOnShrub(effectID string) {
	must(rt.master.lasting.EndLastingEffect(rt.t.Context(), rq(&playv1.EndLastingEffectRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), IdempotencyKey: newKey(), EffectId: effectID, Scope: playv1.EffectEndScope_EFFECT_END_SCOPE_THIS,
	})))
}

// shrubCard is the ID of the master's "Do mestre" card of the condition on the Arbusto.
func (rt *rollsTable) shrubCard() string {
	res := must(rt.master.lasting.ListLastingEffects(rt.t.Context(), rq(&playv1.ListLastingEffectsRequest{CampaignId: rt.campaign, EncounterId: rt.encounter.GetId()})))
	for _, card := range res.GetEffects() {
		if card.GetOriginPt() == "Do mestre" && strings.HasPrefix(card.GetId(), "loose:") && card.GetSourceKey() == sharedCondition && slices.Contains(card.GetTargetIds(), rt.ids["Arbusto"]) {
			return card.GetId()
		}
	}
	rt.t.Fatal("the master reads no card of the mark")
	return ""
}

func (rt *rollsTable) wantSameReads(when string, got, want map[string]string) {
	rt.t.Helper()
	for what, w := range want {
		if got[what] != w {
			rt.t.Errorf("%s: %s = %s\nwant %s", when, what, got[what], w)
		}
	}
}

// withoutLog is the table screen's answer with its log left out.
func withoutLog(t *testing.T, screen string) string {
	t.Helper()
	var all map[string]any
	if err := json.Unmarshal([]byte(screen), &all); err != nil {
		t.Fatalf("read the table screen: %v", err)
	}
	if fight, ok := all["combat"].(map[string]any); ok {
		delete(fight, "log")
	}
	body, err := json.Marshal(all)
	if err != nil {
		t.Fatalf("write the table screen: %v", err)
	}
	return string(body)
}

func TestAHiddenEffectOverAVisibleConditionChangesNothingPlayersRead(t *testing.T) {
	rt := newRollsTable(t)
	rt.markShrub(sharedCondition)
	before := rt.playersRead(t, rt.encounter.GetId())
	effect := rt.hideOnShrub()
	rt.wantSameReads("with the hidden effect", rt.playersRead(t, rt.encounter.GetId()), before)
	rt.endOnShrub(effect)
	rt.wantSameReads("after the hidden effect", rt.playersRead(t, rt.encounter.GetId()), before)
}

func TestAVisibleSourceThatEndsFirstLeavesWhatTheHiddenEffectAloneReads(t *testing.T) {
	encounterReads := func(t *testing.T, visible bool) map[string]string {
		t.Helper()
		rt := newRollsTable(t)
		if visible {
			rt.markShrub(sharedCondition)
		}
		rt.hideOnShrub()
		if visible {
			rt.endOnShrub(rt.shrubCard())
		}
		reads := rt.playersRead(t, rt.encounter.GetId())
		// The logs keep the lines of the mark, which everyone saw being made.
		delete(reads, labelToren+" log")
		delete(reads, labelPens+" log")
		reads["table screen"] = withoutLog(t, reads["table screen"])
		return reads
	}
	alone, ended := encounterReads(t, false), encounterReads(t, true)
	for what, want := range alone {
		if ended[what] != want {
			t.Errorf("%s: after the mark was taken off = %s\nwith the hidden effect alone %s", what, ended[what], want)
		}
	}
}
