package leaktest

import (
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
)

// The line of the master's correction of a character's hit points is for the whole table, and its numbers, with
// whether they are the temporary hit points', are the master's and the character's player's alone (RN-10). The master and
// Toren's player are the positive control; Duda plays nobody.
func TestTheNumbersOfACharactersCorrectionReachNoOtherPlayer(t *testing.T) {
	for _, c := range []struct {
		name      string
		change    *playv1.AdjustCombatantHitPointsRequest
		temporary bool
	}{
		{"hit points", &playv1.AdjustCombatantHitPointsRequest{Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1}}, false},
		{"temporary hit points alone", &playv1.AdjustCombatantHitPointsRequest{HitPointsTemporary: new(int32(5))}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			duda := w.newPerson("Duda")
			w.join(false, duda)
			w.monsterOnTurn("monster:hell-hound", w.secrets.public("correction-name"), false)
			c.change.CampaignId, c.change.EncounterId = w.campaign, w.encounter.GetId()
			c.change.CombatantId, c.change.IdempotencyKey = w.combatant(w.toren).GetId(), newKey()
			must(w.master.combat.AdjustCombatantHitPoints(t.Context(), rq(c.change)))
			for _, r := range []struct {
				who   *person
				reads bool
			}{{w.master, true}, {w.caio, true}, {w.ana, false}, {duda, false}} {
				w.wantTorensLine(t, r.who, r.reads, r.reads && c.temporary)
			}
		})
	}
}

// wantTorensLine reads the log as the person: one line of Toren's correction, with its numbers or without them.
func (w *world) wantTorensLine(t *testing.T, who *person, reads, temporary bool) {
	t.Helper()
	r := who.call(playv1connect.CombatServiceListCombatLogProcedure, &playv1.ListCombatLogRequest{CampaignId: w.campaign, EncounterId: w.encounter.GetId()})
	var log playv1.ListCombatLogResponse
	if err := protojson.Unmarshal(r.body, &log); err != nil {
		t.Fatalf("%s: read the log: %v", who.name, err)
	}
	toren, lines := w.combatant(w.toren).GetId(), 0
	for _, round := range log.GetRounds() {
		for _, l := range round.GetEntries() {
			if l.GetKind() != playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED || l.GetTargetId() != toren {
				continue
			}
			lines++
			if got := l.GetHitPointsDelta() != 0 || l.HitPointsAfter != nil; got != reads || l.GetTemporaryPoints() != temporary {
				t.Errorf("%s: the line has the numbers = %t (temporary %t), want %t (%t): %v", who.name, got, l.GetTemporaryPoints(), reads, temporary, l)
			}
		}
	}
	if lines != 1 {
		t.Errorf("%s: %d lines of Toren's correction, want 1", who.name, lines)
	}
}
