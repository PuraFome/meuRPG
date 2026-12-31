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
		before := z.masterPlace(sym)
		z.correct(sym, total)
		if hidden && total < int32(20) && z.masterPlace(sym) == before {
			t.Error("the creature did not move in the master's order: the row checks nothing")
		}
		if !slices.ContainsFunc(entriesIn(z.log(z.master)), func(e *playv1.CombatLogEntry) bool {
			return e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_INITIATIVE_CORRECTED && e.GetActorId() == z.ids[sym]
		}) {
			t.Error("the master reads no line of the correction: the row checks nothing")
		}
	})
}

// masterPlace is where the combatant stands in the order the master reads.
func (z *effTable) masterPlace(sym string) int {
	z.t.Helper()
	return slices.IndexFunc(z.encounterOf(z.master).GetCombatants(), func(c *playv1.Combatant) bool { return c.GetId() == z.ids[sym] })
}

// undoLast is the master's undo of the last action.
func (z *effTable) undoLast() {
	z.t.Helper()
	must(z.master.combat.UndoLastAction(z.t.Context(), rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: z.log(z.master).GetUndoableEventId(), IdempotencyKey: newKey(),
	})))
}

// undoRun is what the players read and hear in a new world where the master corrected the creature's total and then
// undoes it, or leaves it.
func undoRun(t *testing.T, sym string, total int32, hidden, undoes bool) map[string]string {
	t.Helper()
	z := newEffTableWith(t, effOptions{fixedOrder: true, hideB: hidden})
	z.correct(sym, total)
	return z.heard(t, func() {
		if undoes {
			z.undoLast()
		}
	})
}

func TestTheUndoOfAQuietCorrectionTellsThePlayersNothing(t *testing.T) {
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
			with, without := undoRun(t, tc.sym, tc.total, tc.hidden, true), undoRun(t, tc.sym, tc.total, tc.hidden, false)
			for reader, want := range without {
				if with[reader] != want {
					t.Errorf("%s reads\n%s\nwant\n%s", reader, with[reader], want)
				}
			}
		})
	}
}

// The order of a creature the players see goes back with the undo: they are told.
func TestTheUndoOfASeenCorrectionWorthAtOnceTellsThePlayers(t *testing.T) {
	t.Parallel()
	with := undoRun(t, "A", 5, false, true)
	for _, stream := range []string{"ana's stream", "caio's stream"} {
		if with[stream] == "" {
			t.Errorf("%s is empty, want the hint that the combat changed", stream)
		}
	}
}

// The next round's order (Encounter.next_round_ids) is worked out with the totals that wait and that the reader may read, so
// a player reads the same combat whether an NPC's total, another player's total or nothing waits (#1668, RN-10, RN-20).

var nextRoundMaps = []struct {
	name string
	opts effOptions
}{
	{"a map with fog", effOptions{fixedOrder: true}},
	{"a map without fog", effOptions{fixedOrder: true, noFog: true}},
	{"no map", effOptions{fixedOrder: true, noMap: true}},
}

// nextRoundTable is a fight on Ana's turn with a spectator, where the master corrected each total of waits (symbol and new
// total), in turn; each of them waits for the next round.
func nextRoundTable(t *testing.T, o effOptions, waits ...waitingTotal) (z *effTable, spectator *person) {
	t.Helper()
	z = newEffTableWith(t, o)
	spectator = z.newPerson("Duda")
	z.join(false, spectator)
	for _, w := range waits {
		z.correct(w.sym, w.total)
		if !slices.ContainsFunc(z.encounterOf(z.master).GetCombatants(), func(c *playv1.Combatant) bool {
			return c.GetId() == z.ids[w.sym] && c.InitiativeNext != nil
		}) {
			t.Fatalf("the total of %s does not wait: the row checks nothing", w.sym)
		}
	}
	return z, spectator
}

type waitingTotal struct {
	sym   string
	total int32
}

// copyOf is the whole combat p reads, as one text that two tables built the same way read alike.
func (z *effTable) copyOf(p *person) string {
	z.t.Helper()
	return z.sameWorld(plain(z.t, z.encounterOf(p)))
}

// threeCopies are what Ana, Caio, the spectator and the table screen read.
func threeCopies(t *testing.T, o effOptions, waits ...waitingTotal) map[string]string {
	t.Helper()
	z, spectator := nextRoundTable(t, o, waits...)
	return map[string]string{
		"ana": z.copyOf(z.ana), "caio": z.copyOf(z.caio), "the spectator": z.copyOf(spectator),
		"the table screen": z.sameWorld(plain(t, z.screen())),
	}
}

func TestTheNextRoundTellsNobodyAboutAnotherTotalThatWaits(t *testing.T) {
	t.Parallel()
	for _, m := range nextRoundMaps {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			nothing := threeCopies(t, m.opts)
			for _, tc := range []struct {
				name    string
				waits   waitingTotal
				readers []string
			}{
				{"an NPC's total waits", waitingTotal{"A", 30}, []string{"ana", "caio", "the spectator", "the table screen"}},
				{"Caio's total waits", waitingTotal{"caio", 30}, []string{"ana", "the spectator", "the table screen"}},
				{"Ana's total waits", waitingTotal{"ana", 3}, []string{"caio", "the spectator", "the table screen"}},
			} {
				with := threeCopies(t, m.opts, tc.waits)
				for _, who := range tc.readers {
					if with[who] != nothing[who] {
						t.Errorf("%s: %s reads\n%s\nwant\n%s", tc.name, who, with[who], nothing[who])
					}
				}
			}
		})
	}
}

// With the player's own total waiting they read the next round, and a hidden NPC leaves no id and no gap in it.
func TestTheNextRoundOfAPlayersOwnTotalHidesAHiddenNPC(t *testing.T) {
	t.Parallel()
	for _, m := range nextRoundMaps {
		t.Run(m.name, func(t *testing.T) {
			t.Parallel()
			opts := m.opts
			opts.hideB = true
			own := waitingTotal{"ana", 3}
			run := func(waits ...waitingTotal) string {
				z, _ := nextRoundTable(t, opts, waits...)
				e := z.encounterOf(z.ana)
				next := e.GetNextRoundIds()
				if len(next) == 0 || len(next) != len(e.GetCombatants()) || slices.Contains(next, z.ids["B"]) {
					t.Errorf("Ana's next_round_ids = %v, want every combatant of her copy, and not the hidden one (%s)", next, z.ids["B"])
				}
				return z.copyOf(z.ana)
			}
			if with, without := run(waitingTotal{"B", 30}, own), run(own); with != without {
				t.Errorf("Ana reads\n%s\nwant\n%s", with, without)
			}
		})
	}
}
