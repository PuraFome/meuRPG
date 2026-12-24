package leaktest

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who stands beside whom in a combat without a map (RN-10, RN-25): the master reads all of it; a player reads it on
// their own combatant alone and only the creatures they see; nobody else, the table screen included, reads any of it.
func TestWhoStandsBesideWhomInACombatWithoutAMap(t *testing.T) {
	w := newWorld(t)
	ctx, m := t.Context(), w.master
	// The world's own combat is on a map: end it first.
	must(m.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	sheet := &charactersv1.BasicSheet{HitPointsMax: 40, ArmorClass: 12, SpeedFt: 30}
	seen, _ := w.npc("beside-seen", sheet)
	unseen, _ := w.npc("beside-unseen", sheet)
	e, ids := startBesideFight(t, w, seen, unseen)
	pens, toren, npc, hidden := ids[w.pens.GetId()], ids[w.toren.GetId()], ids[seen.GetId()], ids[unseen.GetId()]
	must(m.combat.BeginCombat(ctx, rq(&playv1.BeginCombatRequest{CampaignId: w.campaign, EncounterId: e.GetId(), IdempotencyKey: newKey()})))
	must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: npc, IdempotencyKey: newKey(), Hidden: false})))
	must(m.combat.SetCombatantHidden(ctx, rq(&playv1.SetCombatantHiddenRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: hidden, IdempotencyKey: newKey(), Hidden: true})))

	logOf := func(p *person) string { return combatLogOf(t, w, p, e.GetId()) }
	before := map[*person]string{w.ana: logOf(w.ana), w.caio: logOf(w.caio)}
	for target, list := range map[string][]string{npc: {pens, toren}, hidden: {pens}} {
		must(m.combat.SetCombatantCover(ctx, rq(&playv1.SetCombatantCoverRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: target, IdempotencyKey: newKey(),
			Cover: playv1.CoverDegree_COVER_DEGREE_NONE, SetBeside: true, BesideIds: list,
		})))
	}

	besideOf := func(p *person) map[string][]string { return besideRead(t, w, p) }
	if got := besideOf(m); len(got[npc]) != 2 || len(got[pens]) != 2 {
		t.Fatalf("the master reads %v, so the scan proves nothing", got)
	}
	for p, own := range map[*person]string{w.ana: pens, w.caio: toren} {
		got := besideOf(p)
		if len(got) != 1 || !slices.Equal(got[own], []string{npc}) {
			t.Errorf("%s reads %v, want only the seen creature beside their own combatant", p.name, got)
		}
		if after := logOf(p); after != before[p] {
			t.Errorf("%s's log changed with the master's list: %s", p.name, after)
		}
	}
	screen := jsonOf(must(m.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))))
	requireClean(t, "the table screen", "the screen", screen, []string{"besideIds", "besideNewIds", "beside_set", hidden})

	// The player's own answers: the target beside, and what a movement leaves, never the hidden one.
	opts := jsonOf(must(w.ana.combat.GetTurnOptions(ctx, rq(&playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: pens}))))
	requireHolds(t, w.ana.name, "her turn options", opts, []string{`"beside":`})
	requireClean(t, w.ana.name, "her turn options", opts, []string{hidden})
	res := must(w.ana.combat.SpendMovement(ctx, rq(&playv1.SpendMovementRequest{CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: pens, IdempotencyKey: newKey(), DistanceFt: 5})))
	if !slices.Equal(res.GetLeftIds(), []string{npc}) {
		t.Errorf("left_ids of her movement = %v, want the seen creature alone", res.GetLeftIds())
	}
	requireClean(t, w.ana.name, "her movement's answer", jsonOf(res), []string{hidden, "besideNewIds"})
}

// startBesideFight starts the combat without a map with the two NPCs, Pensantus first in the order. The ids
// are the combatants', by character.
func startBesideFight(t *testing.T, w *world, seen, unseen *charactersv1.Character) (*playv1.Encounter, map[string]string) {
	t.Helper()
	ctx, m := t.Context(), w.master
	e := must(m.combat.StartEncounter(ctx, rq(&playv1.StartEncounterRequest{
		CampaignId: w.campaign, IdempotencyKey: newKey(), Name: "Emboscada", Mode: playv1.EncounterMode_ENCOUNTER_MODE_THEATRE,
		Participants: []*playv1.Participant{{CharacterId: seen.GetId()}, {CharacterId: unseen.GetId()}},
	}))).GetEncounter()
	ids := map[string]string{}
	for _, c := range e.GetCombatants() {
		ids[c.GetCharacterId()] = c.GetId()
		face := int32(1)
		if c.GetCharacterId() == w.pens.GetId() {
			face = 20
		}
		must(m.combat.SubmitInitiative(ctx, rq(&playv1.SubmitInitiativeRequest{
			CampaignId: w.campaign, EncounterId: e.GetId(), CombatantId: c.GetId(), IdempotencyKey: newKey(),
			Roll: &playv1.SubmitInitiativeRequest_D20Face{D20Face: face},
		})))
	}
	return e, ids
}

// combatLogOf is the combat's log as the person reads it.
func combatLogOf(t *testing.T, w *world, p *person, encounter string) string {
	t.Helper()
	out := ""
	for _, r := range must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: encounter}))).GetRounds() {
		out += jsonOf(r)
	}
	return out
}

// besideRead is what the person reads of who stands beside whom, by combatant; new marks are the master's.
func besideRead(t *testing.T, w *world, p *person) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	enc := must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: w.campaign}))).GetEncounter()
	for _, c := range enc.GetCombatants() {
		if len(c.GetBesideIds()) > 0 {
			out[c.GetId()] = c.GetBesideIds()
		}
		if p != w.master && len(c.GetBesideNewIds()) > 0 {
			t.Errorf("%s reads beside_new_ids on %s", p.name, c.GetId())
		}
	}
	return out
}
