package leaktest

import (
	"bytes"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The line of the master's correction of a character's hit points is for the whole table, and its numbers are
// the master's and the character's player's alone (RN-10). The master and Toren's player are the positive control.
func TestTheNumbersOfACharactersCorrectionReachNoOtherPlayer(t *testing.T) {
	w := newWorld(t)
	w.monsterOnTurn("monster:hell-hound", w.secrets.public("correction-name"), false)
	must(w.master.combat.AdjustCombatantHitPoints(t.Context(), rq(&playv1.AdjustCombatantHitPointsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: w.combatant(w.toren).GetId(), IdempotencyKey: newKey(),
		Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1},
	})))
	read := &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()}
	for _, c := range []struct {
		who   *person
		reads bool
	}{{w.master, true}, {w.caio, true}, {w.ana, false}} {
		r := c.who.call(playv1connect.CombatServiceListCombatLogProcedure, read)
		if !bytes.Contains(r.body, []byte("HIT_POINTS_ADJUSTED")) {
			t.Errorf("%s: the log has no line of the correction: %s", c.who.name, r.body)
		}
		if got := bytes.Contains(r.body, []byte(`"hitPointsDelta"`)) || bytes.Contains(r.body, []byte(`"hitPointsAfter"`)); got != c.reads {
			t.Errorf("%s: the log has the numbers = %t, want %t: %s", c.who.name, got, c.reads, r.body)
		}
	}
}
