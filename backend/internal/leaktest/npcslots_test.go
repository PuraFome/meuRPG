package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// An NPC's slot table and spell attack bonus (GetTurnOptionsResponse.npc_spell_slots and npc_spell_attack_bonus,
// #1586) are the master's: the two players and the table screen read neither.
func TestAnNPCsSlotTableAndAttackBonusAreTheMasters(t *testing.T) {
	w := newWorld(t)
	mage := w.monsterOnTurn("monster:mage", w.secrets.public("mage-name"), false)
	options := func(combatantID string) *playv1.GetTurnOptionsRequest {
		return &playv1.GetTurnOptionsRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: combatantID}
	}
	fields := [][]byte{[]byte("npcSpellSlots"), []byte("npcSpellAttackBonus")}
	carries := func(body []byte) bool { return bytes.Contains(body, fields[0]) || bytes.Contains(body, fields[1]) }

	master := w.master.call(playv1connect.CombatServiceGetTurnOptionsProcedure, options(mage.GetId()))
	if !master.ok() || !bytes.Contains(master.body, fields[0]) || !bytes.Contains(master.body, fields[1]) {
		t.Fatalf("the master's options of the mage carry no slot table: the rest proves nothing: %d %s", master.status, shorten(master.body))
	}
	for _, p := range []*person{w.ana, w.caio} {
		if r := p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, options(mage.GetId())); r.ok() || carries(r.body) {
			t.Errorf("%s reads the options of the mage: %d %s", p.name, r.status, shorten(r.body))
		}
	}
	// Caio's own options carry neither, whoever asks.
	toren := w.combatant(w.toren).GetId()
	for _, p := range []*person{w.caio, w.master} {
		if r := p.call(playv1connect.CombatServiceGetTurnOptionsProcedure, options(toren)); !r.ok() || carries(r.body) {
			t.Errorf("%s reads Toren's options: status %d, body %s", p.name, r.status, shorten(r.body))
		}
	}
	screen := must(w.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: w.campaign})))
	if body := []byte(jsonOf(screen)); carries(body) {
		t.Errorf("the table screen carries them: %s", shorten(body))
	}
}
