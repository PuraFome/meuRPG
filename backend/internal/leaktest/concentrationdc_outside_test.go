package leaktest

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The concentration DC outside a combat is the master's alone (RN-10, RN-22): after a trap's damage and after a
// correction, no player, neither another one nor the concentrating character's own, reads it in an answer, the log or
// the stream, and the table screen is told nothing of it.
func TestTheConcentrationDCOutsideACombatIsTheMastersAlone(t *testing.T) {
	w := newWorld(t)
	ctx := t.Context()
	must(w.master.combat.EndEncounter(ctx, rq(&playv1.EndEncounterRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), IdempotencyKey: newKey()})))
	if _, err := w.pool.Exec(ctx, `INSERT INTO spell_casts (campaign_id, game_session_id, caster_id, spell_key, status, concentrating, lasts, started_at, cast_at)
		VALUES ($1, $2, $3, 'spell:barkskin', 'active', true, true, now(), now())`, w.campaign, w.session, w.toren.GetId()); err != nil {
		t.Fatalf("make Toren concentrate: %v", err)
	}
	// Temporary hit points far above his own, so that large damage leaves him up and the two DCs are unlike any other number.
	temp := func(n int32) *playv1.AdjustCharacterVitalsResponse {
		return must(w.master.play.AdjustCharacterVitals(ctx, rq(&playv1.AdjustCharacterVitalsRequest{
			CampaignId: w.campaign, CharacterId: w.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.toren.GetId()), HitPointsTemporary: &n,
		})))
	}
	temp(200)
	w.secrets.number("trap-concentration-dc", 41, "dc")
	w.secrets.number("correction-concentration-dc", 43, "dc")

	must(w.master.play.FireTrap(ctx, rq(&playv1.FireTrapRequest{CampaignId: w.campaign, MapId: w.fogMap, PointId: w.pts["trap-guardroom"].GetId(), TargetIds: []string{w.toren.GetId()}, IdempotencyKey: newKey()})))
	firedTrapIsPublic(w)
	var damage string
	for _, d := range must(w.master.play.ListTrapDamages(ctx, rq(&playv1.ListTrapDamagesRequest{CampaignId: w.campaign}))).GetDamages() {
		if d.GetCharacterId() == w.toren.GetId() && d.GetStatus() == playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED {
			damage = d.GetId()
		}
	}
	if damage == "" {
		t.Fatal("the trap left Toren no damage to apply")
	}

	players := map[*person]*streamWatcher{w.ana: w.watchStream(w.ana), w.caio: w.watchStream(w.caio)}
	tv := w.watchTV(w.master)
	w.settle(players[w.ana], players[w.caio])

	amount := int32(82)
	applied := must(w.master.play.ApplyTrapDamage(ctx, rq(&playv1.ApplyTrapDamageRequest{CampaignId: w.campaign, TrapDamageId: damage, IdempotencyKey: newKey(), Amount: &amount})))
	if applied.GetConcentrationDc() != 41 {
		t.Fatalf("the master reads the DC %d after the trap, want 41: the scan proves nothing", applied.GetConcentrationDc())
	}
	if got := temp(32).GetConcentrationDc(); got != 43 {
		t.Fatalf("the master reads the DC %d after the correction, want 43: the scan proves nothing", got)
	}
	w.settle(players[w.ana], players[w.caio])

	tv.mu.Lock()
	defer tv.mu.Unlock()
	w.scanForTheDCs(t, players, tv.events)
}

// scanForTheDCs says where a player's answers, log or stream, or the table screen, hold one of the two DCs.
func (w *world) scanForTheDCs(t *testing.T, players map[*person]*streamWatcher, screen []*playv1.WatchTableScreenResponse) {
	t.Helper()
	for p, sw := range players {
		for _, ev := range sw.since(0) {
			w.wantNoDC(t, p.name+"'s stream", asReply(ev))
		}
		for _, r := range w.reads(p) {
			w.wantNoDC(t, p.name, r)
		}
		casts := p.call(playv1connect.CastingServiceListSpellCastsProcedure, &playv1.ListSpellCastsRequest{CampaignId: w.campaign})
		live := p.call(playv1connect.PlayServiceGetLiveSessionProcedure, &playv1.GetLiveSessionRequest{CampaignId: w.campaign})
		for _, r := range []reply{casts, live} {
			if !r.ok() {
				t.Fatalf("%s: status %d %s, the scan proves nothing", p.name, r.status, r.body)
			}
			w.wantNoDC(t, p.name, r)
		}
	}
	for _, ev := range screen {
		w.wantNoDC(t, "the table screen", asReply(ev))
	}
}

func (w *world) wantNoDC(t *testing.T, who string, r reply) {
	t.Helper()
	for _, kind := range []string{"trap-concentration-dc", "correction-concentration-dc"} {
		if c := w.canaryOf(kind); holdsNumber(r, c) {
			t.Errorf("%s holds %s: %s", who, c, jsonOf(r.msg))
		}
	}
}
