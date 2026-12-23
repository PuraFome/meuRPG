package leaktest

import (
	"slices"
	"testing"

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
	adjusted := temp(200 - 2*saveDCConcentration)
	if adjusted.GetConcentrationDc() != saveDCConcentration {
		t.Fatalf("the master reads DC %d, want %d", adjusted.GetConcentrationDc(), saveDCConcentration)
	}
	must(w.master.combat.AskConcentrationSave(ctx, rq(&playv1.AskConcentrationSaveRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: toren.GetId(), Damage: 2 * saveDCConcentration, IdempotencyKey: newKey(),
	})))
	for _, p := range []*person{w.ana, w.caio} {
		for _, r := range w.reads(p) {
			for _, f := range w.inspect(p, r, nil) {
				t.Errorf("%s: %s", p.name, f)
			}
			if holdsNumber(r, dc) {
				t.Errorf("%s reads the DC: %s", p.name, r.body)
			}
		}
	}
	if !slices.ContainsFunc(w.reads(w.master), func(r reply) bool { return holdsNumber(r, dc) }) {
		t.Error("the master's reads do not hold the DC: the needle is unreachable")
	}
}
