package leaktest

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master corrects the initiative of a creature of his own: the players read, and hear, what they read and hear when
// he does nothing (#1668, RN-10, RN-20). The turn is Ana's; the order is Ana, Caio, A, B, C.

// correct is the dry run and the write of a new total, as the master.
func (z *effTable) correct(sym string, total int32) {
	z.t.Helper()
	req := &playv1.CorrectInitiativeRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), CombatantId: z.ids[sym], IdempotencyKey: newKey(), Total: &total, DryRun: true,
	}
	answer := must(z.master.combat.CorrectInitiative(z.t.Context(), rq(req))).GetCorrection()
	req.DryRun, req.Expected, req.IdempotencyKey = false, answer, newKey()
	must(z.master.combat.CorrectInitiative(z.t.Context(), rq(req)))
}

// heard is every answer of the two players and the table screen after the master's call, and the kinds of the events
// each player's stream got.
func (z *effTable) heard(t *testing.T, write func()) map[string]string {
	t.Helper()
	readers := map[string]*person{"ana": z.ana, "caio": z.caio}
	since := map[string]int64{}
	for name, p := range readers {
		since[name] = z.log(p).GetLastSeq()
	}
	out := map[string]string{}
	hints := z.heardRemoving(t, func() {
		write()
		out["the table screen"] = screenRevision.ReplaceAllString(z.sameWorld(jsonOf(z.screen())), "")
		for name, p := range readers {
			out[name+"'s log"] = z.sameWorld(jsonOf(z.log(p)))
			out[name+"'s log since"] = z.sameWorld(jsonOf(must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{CampaignId: z.campaign, EncounterId: z.enc.GetId(), SinceSeq: since[name]})))))
			out[name+"'s combat"] = cardOrigin.ReplaceAllString(z.sameWorld(jsonOf(z.encounterOf(p))), "")
		}
	})
	out["ana's stream"], out["caio's stream"] = hints[0], hints[1]
	return out
}

func TestACorrectionOfTheMastersCreatureTellsThePlayersNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sym string
		total     int32
		hidden    bool
	}{
		{"hidden, at once", "B", 10, true},
		{"hidden, waiting", "B", 30, true},
		{"seen, waiting", "A", 30, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			with, without := correctionRun(t, tc.sym, tc.total, tc.hidden, true), correctionRun(t, tc.sym, tc.total, tc.hidden, false)
			for reader, want := range without {
				if with[reader] != want {
					t.Errorf("%s reads\n%s\nwant\n%s", reader, with[reader], want)
				}
			}
		})
	}
}

// correctionRun is what the players read and hear in a new world where the master corrects the creature's total, or does
// nothing.
func correctionRun(t *testing.T, sym string, total int32, hidden, corrects bool) map[string]string {
	t.Helper()
	z := newEffTableWith(t, effOptions{fixedOrder: true, hideB: hidden})
	if !hidden && !z.sees(z.ana, z.ids[sym]) {
		t.Fatal("Ana does not see the creature: the row checks nothing")
	}
	return z.heard(t, func() {
		if !corrects {
			return
		}
		z.correct(sym, total)
		if !slices.ContainsFunc(entriesIn(z.log(z.master)), func(e *playv1.CombatLogEntry) bool {
			return e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_INITIATIVE_CORRECTED && e.GetActorId() == z.ids[sym]
		}) {
			t.Error("the master reads no line of the correction: the row checks nothing")
		}
	})
}
