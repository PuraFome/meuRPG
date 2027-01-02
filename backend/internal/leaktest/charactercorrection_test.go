package leaktest

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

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

// That the master has just corrected the hit points is said on the vitals message, to the master and the character's own
// player: another player and the table screen get no message at all, from either call.
func TestTheNewsOfACorrectionReachesNoOtherPlayer(t *testing.T) {
	w := newWorld(t)
	duda := w.newPerson("Duda")
	w.join(false, duda)
	w.monsterOnTurn("monster:hell-hound", w.secrets.public("correction-news"), false)
	master, caio, ana, other := w.watchStream(w.master), w.watchStream(w.caio), w.watchStream(w.ana), w.watchStream(duda)
	tv := w.watchTV(w.master)
	w.settle(master, caio, ana, other)
	streams := []*streamWatcher{master, caio, ana, other}
	from := make([]int, len(streams))
	for i, sw := range streams {
		from[i] = sw.count()
	}

	must(w.master.play.AdjustCharacterVitals(t.Context(), rq(&playv1.AdjustCharacterVitalsRequest{
		CampaignId: w.campaign, CharacterId: w.toren.GetId(), IdempotencyKey: newKey(), ExpectedRevision: w.master.revisionOf(w, w.toren.GetId()),
		HitPointsTemporary: proto.Int32(5),
	})))
	must(w.master.combat.AdjustCombatantHitPoints(t.Context(), rq(&playv1.AdjustCombatantHitPointsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: w.combatant(w.toren).GetId(), IdempotencyKey: newKey(),
		Change: &playv1.AdjustCombatantHitPointsRequest_Damage{Damage: 1},
	})))
	w.settle(master, caio, ana, other)

	for i, sw := range streams {
		var got []bool
		for _, ev := range sw.since(from[i]) {
			if v := ev.GetVitalsChanged(); v != nil {
				got = append(got, v.GetCorrected())
			}
		}
		want := []bool{true, true}
		if i >= 2 {
			want = nil
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s hears corrected = %v, want %v", sw.p.name, got, want)
		}
	}
	requireContentless(t, tv, []string{"corrected", "vitalsChanged"})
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
