package leaktest

import (
	"regexp"
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The master's "Deixar passar" of a readied attack whose question can no longer be answered (RN-10): what the players and the
// table screen read does not say why, and is the same whether the master hid the creature or it went where nobody sees it.

// passedRead is what each reader gets of a fight after such a pass, with ids and times made alike.
func passedRead(t *testing.T, lose func(rt *rollsTable, target string)) map[string]string {
	t.Helper()
	rt := newRollsTable(t)
	w, caio := rt.world, rt.caio
	ctx := t.Context()
	rt.toTurn(labelToren)
	toren := rt.combatantOf(rt.master, labelToren)
	trigger := w.secrets.marker("readied-passed-trigger", caio)
	readied := must(caio.ready.ReadyAction(ctx, rq(&playv1.ReadyActionRequest{
		CampaignId: w.campaign, EncounterId: rt.encounterOf(rt.master).GetId(), CombatantId: toren.GetId(), IdempotencyKey: newKey(),
		TriggerText: trigger, Kind: playv1.ReadiedKind_READIED_KIND_ATTACK, ActionKey: dagger, TargetCombatantId: rt.ids["Esqueleto"],
	}))).GetEncounter()
	rt.giveDie(labelToren)
	cur := rt.encounterOf(rt.master)
	w.encounter = must(rt.master.combat.EndTurn(ctx, rq(&playv1.EndTurnRequest{
		CampaignId: w.campaign, EncounterId: cur.GetId(), IdempotencyKey: newKey(), ExpectedCombatantId: cur.GetCurrentCombatantId(), ExpectedRound: cur.GetRound(),
	}))).GetEncounter()
	i := slices.IndexFunc(readied.GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == toren.GetId() })
	must(rt.master.ready.FireReadied(ctx, rq(&playv1.FireReadiedRequest{CampaignId: w.campaign, EncounterId: cur.GetId(), ReadiedId: readied.GetCombatants()[i].GetReadied().GetId(), IdempotencyKey: newKey()})))
	window := rt.encounterOf(rt.master).GetReactionWindows()[0].GetId()
	held := must(caio.combat.AnswerReaction(ctx, rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: cur.GetId(), WindowId: window, Answer: playv1.ReactionChoice_REACTION_CHOICE_USE,
		Roll: &playv1.AnswerReactionRequest_Typed{Typed: 14}, IdempotencyKey: newKey(),
	}))).GetHeldRollOffer()
	if held.GetHoldId() == "" {
		t.Fatal("the release asked no question")
	}
	lose(rt, rt.ids["Esqueleto"])
	must(rt.master.combat.AnswerReaction(ctx, rq(&playv1.AnswerReactionRequest{
		CampaignId: w.campaign, EncounterId: cur.GetId(), WindowId: window, Answer: playv1.ReactionChoice_REACTION_CHOICE_PASS, IdempotencyKey: newKey(),
	})))
	if len(rt.listHeld(rt.master)) != 0 {
		t.Fatal("the question is still open after the pass")
	}
	return rt.playersRead(t, cur.GetId())
}

// revisions are the counters that tell two runs apart and nothing about the creature.
var revisions = regexp.MustCompile(`"(revision|seq)":\s*"?-?\d+"?`)

// playersRead is the whole answers of the readier, another player and the table screen.
func (rt *rollsTable) playersRead(t *testing.T, encounterID string) map[string]string {
	t.Helper()
	w := rt.world
	out := map[string]string{}
	alike := func(body []byte) string { return revisions.ReplaceAllString(normalizeRead(string(body)), `"$1":0`) }
	for label, p := range map[string]*person{labelToren: rt.caio, labelPens: rt.ana} {
		enc := p.call(playv1connect.CombatServiceGetEncounterProcedure, &playv1.GetEncounterRequest{CampaignId: w.campaign})
		log := must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounterID})))
		// A walk out of sight writes its own line, which a hidden creature does not: it is no part of the pass.
		for _, r := range log.GetRounds() {
			r.Entries = slices.DeleteFunc(r.Entries, func(e *playv1.CombatLogEntry) bool {
				return e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_MOVED
			})
		}
		logBody, err := protojson.Marshal(log)
		if err != nil {
			t.Fatalf("marshal the log: %v", err)
		}
		options := p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, &playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: encounterID, CombatantId: rt.ids[label]})
		asked := p.call(playv1connect.ResourceServiceListHeldRollsProcedure, &playv1.ListHeldRollsRequest{CampaignId: w.campaign})
		out[label+" encounter"], out[label+" log"] = alike(enc.body), alike(logBody)
		out[label+" turn options"], out[label+" held rolls"] = alike(options.body), alike(asked.body)
		for _, f := range w.inspect(p, enc, nil) {
			t.Errorf("%s: %s", p.name, f)
		}
	}
	screen, err := protojson.Marshal(w.readScreen(t, "after the master passed the readied attack", w.tvReader(), nil))
	if err != nil {
		t.Fatalf("marshal the table screen: %v", err)
	}
	out["table screen"] = alike(screen)
	return out
}

func TestAPassedReadiedAttackReadsTheSameWhateverHidTheTarget(t *testing.T) {
	var hidden, walled map[string]string
	t.Run("the master hides the target", func(t *testing.T) {
		hidden = passedRead(t, func(rt *rollsTable, target string) {
			must(rt.master.combat.SetCombatantHidden(t.Context(), rq(&playv1.SetCombatantHiddenRequest{
				CampaignId: rt.campaign, EncounterId: rt.encounterOf(rt.master).GetId(), CombatantId: target, IdempotencyKey: newKey(), Hidden: true,
			})))
		})
	})
	t.Run("the target goes behind walls", func(t *testing.T) {
		walled = passedRead(t, func(rt *rollsTable, target string) {
			rt.placeForced(rt.master, rt.encounterOf(rt.master).GetId(), placement{target, 19, 3})
		})
	})
	for what, got := range hidden {
		if got != walled[what] {
			t.Errorf("%s: hidden by the master %s\nbehind walls %s", what, got, walled[what])
		}
	}
}
