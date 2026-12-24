package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The DC the master's change of hit points answers, and the window the save he then asks of Toren opens: with the table
// hiding the DCs of saves, no player reads it, Toren's own included; the master does (the positive control).
func TestTheDCOfAnAskedConcentrationSaveStaysTheMasters(t *testing.T) {
	w := newWorld(t)
	w.secrets.number("concentration-save-dc", saveDCConcentration, "dc")
	dc := w.canaryOf("concentration-save-dc")
	toren, _ := w.banditsTurn()
	ctx := t.Context()
	if _, err := w.pool.Exec(ctx, `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, toren.GetId(), "spell:web"); err != nil {
		t.Fatalf("make Toren concentrate: %v", err)
	}
	// Temporary hit points far above the blow, so that Toren stays up whatever his own hit points are.
	temp := func(n int32) *playv1.AdjustCharacterVitalsResponse {
		return must(w.master.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.toren.GetId()), HitPointsTemporary: &n,
		})))
	}
	temp(200)
	players := map[*person]*streamWatcher{w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}
	tv := w.watchTV(w.master)
	rev := must(w.master.screen.GetTableScreen(ctx, rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign}))).GetChoiceRevision()
	w.chooseScreen(t, rev, false, playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT)
	w.settle(players[w.ana], players[w.caio])
	adjusted := temp(200 - 2*saveDCConcentration)
	if adjusted.GetConcentrationDc() != saveDCConcentration {
		t.Fatalf("the master reads DC %d, want %d", adjusted.GetConcentrationDc(), saveDCConcentration)
	}
	tvReader := w.tvReader()
	before := w.readScreen(t, "the combat, before the ask", tvReader, nil)
	if before.GetStage().GetKind() != playv1.TableScreenKind_TABLE_SCREEN_KIND_COMBAT {
		t.Fatalf("the pinned screen = %v, want the combat", before.GetStage().GetKind())
	}
	changed := tv.count("changed")
	w.askSave(toren.GetId(), 2*saveDCConcentration)
	waitChanged(t, tv, changed, "the ask")
	after := w.readScreen(t, "the combat, after the ask", tvReader, nil)
	if !proto.Equal(before, after) {
		t.Errorf("a save that waits changed what the TV shows:\n\tbefore: %v\n\tafter:  %v", before, after)
	}
	if holdsNumber(asReply(after), dc) {
		t.Error("the table screen reads the DC")
	}
	w.wantNoAskedDC(t, players, dc)
	if !slices.ContainsFunc(w.reads(w.master), func(r reply) bool { return holdsNumber(r, dc) }) {
		t.Error("the master's reads do not hold the DC: the needle is unreachable")
	}
}

// askSave is the master's AskConcentrationSave of the combatant.
func (w *world) askSave(combatantID string, damage int32) {
	w.t.Helper()
	must(w.master.combat.AskConcentrationSave(w.t.Context(), rq(&playv1.AskConcentrationSaveRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: combatantID, Damage: damage, IdempotencyKey: newKey(),
	})))
}

// wantNoAskedDC says where a player's reads or stream hold the DC.
func (w *world) wantNoAskedDC(t *testing.T, players map[*person]*streamWatcher, dc *canary) {
	t.Helper()
	w.settle(players[w.ana], players[w.caio])
	for p, sw := range players {
		for _, ev := range sw.since(0) {
			if holdsNumber(asReply(ev), dc) {
				t.Errorf("%s's stream holds the DC: %v", p.name, ev)
			}
		}
		for _, r := range w.reads(p) {
			for _, f := range w.inspect(p, r, nil) {
				t.Errorf("%s: %s", p.name, f)
			}
			if holdsNumber(r, dc) {
				t.Errorf("%s reads the DC: %s", p.name, r.body)
			}
		}
	}
}

// A failed save tells who it changes (RN-10). Of a hidden NPC that holds nothing: no player hears or reads anything. Of one
// that holds an effect on a creature a player sees: that player is told the combat changed and reads it changed. Of a
// visible one: they are told, and their log has it.
func TestAFailedAskedSaveOfAnNPCTellsThePlayersWhatADamageWould(t *testing.T) {
	w := newWorld(t)
	bandit := w.combatant(w.bandit)
	if !bandit.GetHidden() {
		t.Fatal("the bandit is not hidden: the check needs a hidden NPC")
	}
	players := map[*person]*streamWatcher{w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}
	w.checkHiddenFailedAsk(t, players, bandit.GetId())
	w.checkHiddenFailedAskThatHolds(t, players, bandit.GetId())
	w.checkVisibleFailedAsk(t, players, bandit.GetId())
}

// makeConcentrate puts the combatant on a spell.
func (w *world) makeConcentrate(t *testing.T, combatantID string) {
	t.Helper()
	if _, err := w.pool.Exec(t.Context(), `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, combatantID, "spell:web"); err != nil {
		t.Fatalf("make the combatant concentrate: %v", err)
	}
}

// checkHiddenFailedAskThatHolds asks a save the hidden NPC fails while it holds an effect on Toren, and finds Caio told.
func (w *world) checkHiddenFailedAskThatHolds(t *testing.T, players map[*person]*streamWatcher, npcID string) {
	t.Helper()
	w.makeConcentrate(t, npcID)
	toren := w.combatant(w.toren)
	if _, err := w.pool.Exec(t.Context(), `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id)
		SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:web', 'spell', 'concentration', true, $2 FROM combatants WHERE id = $1`,
		toren.GetId(), npcID); err != nil {
		t.Fatalf("hold an effect: %v", err)
	}
	w.settle(players[w.ana], players[w.caio])
	before := w.reads(w.caio)[0]
	mark := len(players[w.caio].since(0))
	w.askSave(npcID, 200)
	w.settle(players[w.ana], players[w.caio])
	if kinds := eventKinds(players[w.caio].since(mark)); !slices.Contains(kinds, "encounter_changed") {
		t.Errorf("Caio heard %v, want encounter_changed", kinds)
	}
	if after := w.reads(w.caio)[0]; proto.Equal(before.msg, after.msg) {
		t.Errorf("Caio reads the same combat after the save: %s", after.body)
	}
}

// checkHiddenFailedAsk asks a save the hidden NPC fails, and finds no player told or reading anything of it.
func (w *world) checkHiddenFailedAsk(t *testing.T, players map[*person]*streamWatcher, npcID string) {
	t.Helper()
	w.makeConcentrate(t, npcID)
	w.settle(players[w.ana], players[w.caio])
	before := map[*person][]reply{w.ana: w.reads(w.ana), w.caio: w.reads(w.caio)}
	mark := map[*person]int{w.ana: len(players[w.ana].since(0)), w.caio: len(players[w.caio].since(0))}
	w.askSave(npcID, 200) // half of it is a DC no roll reaches
	after := map[*person][]reply{w.ana: w.reads(w.ana), w.caio: w.reads(w.caio)}
	w.settle(players[w.ana], players[w.caio])
	for p, sw := range players {
		w.wantNothingNew(t, p, eventKinds(sw.since(mark[p])), before[p], after[p])
	}
}

// wantNothingNew says where the player heard of the save, or reads another thing after it.
func (w *world) wantNothingNew(t *testing.T, p *person, kinds []string, before, after []reply) {
	t.Helper()
	for _, k := range []string{"encounter_changed", "combat_log_changed", "reaction_window_opened", "reaction_window_closed", "vitals_changed", "spell_casts_changed"} {
		if slices.Contains(kinds, k) {
			t.Errorf("%s heard %q of a hidden NPC's save: %v", p.name, k, kinds)
		}
	}
	for i, r := range after {
		if !proto.Equal(before[i].msg, r.msg) {
			t.Errorf("%s reads another thing after the save of a hidden NPC: %s", p.name, r.body)
		}
		for _, f := range w.inspect(p, r, nil) {
			t.Errorf("%s: %s", p.name, f)
		}
	}
}

// checkVisibleFailedAsk brings the NPC into Caio's sight, asks a save it fails, and finds him told.
func (w *world) checkVisibleFailedAsk(t *testing.T, players map[*person]*streamWatcher, npcID string) {
	t.Helper()
	w.banditsTurn() // the bandit comes into sight, next to Toren
	must(w.master.maps.SetMapFog(t.Context(), rq(&mapsv1.SetMapFogRequest{CampaignId: w.campaign, MapId: w.fogMap, FogEnabled: new(true), BaseLight: mapsv1.LightLevel_LIGHT_LEVEL_BRIGHT.Enum()})))
	w.makeConcentrate(t, npcID)
	logBefore := w.reads(w.caio)[1]
	w.settle(players[w.ana], players[w.caio])
	seen := len(players[w.caio].since(0))
	w.askSave(npcID, 200)
	w.settle(players[w.ana], players[w.caio])
	kinds := eventKinds(players[w.caio].since(seen))
	for _, want := range []string{"encounter_changed", "combat_log_changed"} {
		if !slices.Contains(kinds, want) {
			t.Errorf("Caio heard %v of a visible NPC's failed save, want %s", kinds, want)
		}
	}
	if logAfter := w.reads(w.caio)[1]; proto.Equal(logBefore.msg, logAfter.msg) {
		t.Errorf("Caio's log is the same after a visible NPC's failed save: %s", logAfter.body)
	}
}

// eventKinds are the kinds of the stream's events.
func eventKinds(events []*playv1.WatchGameSessionResponse) []string {
	out := make([]string, 0, len(events))
	for _, ev := range events {
		out = append(out, eventCase(ev))
	}
	return out
}
