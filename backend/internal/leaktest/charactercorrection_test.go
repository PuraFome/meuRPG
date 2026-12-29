package leaktest

import (
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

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
		var log playv1.ListCombatLogResponse
		if err := protojson.Unmarshal(r.body, &log); err != nil {
			t.Fatalf("%s: read the log: %v", c.who.name, err)
		}
		w.wantTorensLine(t, c.who, &log, c.reads)
	}
}

func (w *world) wantTorensLine(t *testing.T, who *person, log *playv1.ListCombatLogResponse, reads bool) {
	t.Helper()
	toren, lines := w.combatant(w.toren).GetId(), 0
	for _, round := range log.GetRounds() {
		for _, l := range round.GetEntries() {
			if l.GetKind() != playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED || l.GetTargetId() != toren {
				continue
			}
			lines++
			if got := l.GetHitPointsDelta() != 0 || l.HitPointsAfter != nil; got != reads {
				t.Errorf("%s: the line has the numbers = %t, want %t: %v", who.name, got, reads, l)
			}
		}
	}
	if lines != 1 {
		t.Errorf("%s: %d lines of Toren's correction, want 1", who.name, lines)
	}
}
