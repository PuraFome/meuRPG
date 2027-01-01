package leaktest

import (
	"slices"
	"strings"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master takes a hidden creature out of a running fight and undoes it: the players read what they read in a world
// where it never left, also once the creature is shown (RN-10).

// removalReads is what the players and the table screen read, and what the players' streams said, in one world.
type removalReads struct {
	unshown, shown map[string]string
	heard          [2]string
}

// playersAnswers adds to out the combat, the log, the log since the seq each player held and the table screen.
func (z *effTable) playersAnswers(t *testing.T, since map[*person]int64, out map[string]string) {
	t.Helper()
	for _, p := range []*person{z.ana, z.caio} {
		out[p.name+": the combat"] = normalizeRead(plain(t, must(p.combat.GetEncounter(t.Context(), rq(&playv1.GetEncounterRequest{CampaignId: z.campaign})))))
		out[p.name+": the log"] = normalizeRead(plain(t, z.log(p)))
		out[p.name+": the log since"] = normalizeRead(plain(t, must(p.combat.ListCombatLog(t.Context(), rq(&playv1.ListCombatLogRequest{
			CampaignId: z.campaign, EncounterId: z.enc.GetId(), SinceSeq: since[p],
		})))))
	}
	out["the table screen"] = normalizeRead(plain(t, must(z.master.screen.GetTableScreen(t.Context(), rq(&playv1.GetTableScreenRequest{CampaignId: z.campaign})))))
}

// leaveAndComeBack removes the hidden B and undoes it, with the master's line of its leaving as the control.
func (z *effTable) leaveAndComeBack(t *testing.T) {
	t.Helper()
	z.remove("B")
	if !saysSomebodyLeft(z.log(z.master)) {
		t.Fatal("the master reads no line of who left: the row checks nothing")
	}
	undoable := z.log(z.master).GetUndoableEventId()
	must(z.master.combat.UndoLastAction(t.Context(), rq(&playv1.UndoLastActionRequest{
		CampaignId: z.campaign, EncounterId: z.enc.GetId(), ExpectedEventId: undoable, IdempotencyKey: newKey(),
	})))
}

func saysSomebodyLeft(log *playv1.ListCombatLogResponse) bool {
	return slices.ContainsFunc(entriesIn(log), func(e *playv1.CombatLogEntry) bool {
		return e.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_COMBATANT_LEFT
	})
}

// hiddenRemovalWorld is a table with B hidden, where B leaves and comes back or nothing happens, and then is shown.
func hiddenRemovalWorld(t *testing.T, leaves bool) (got removalReads) {
	t.Helper()
	z := newEffTableWith(t, effOptions{hideB: true, fixedOrder: true})
	z.tableScreenOfTheCombat(t)
	since := map[*person]int64{z.ana: z.log(z.ana).GetLastSeq(), z.caio: z.log(z.caio).GetLastSeq()}
	got.unshown, got.shown = map[string]string{}, map[string]string{}
	got.heard = z.heardRemoving(t, func() {
		if leaves {
			z.leaveAndComeBack(t)
		}
		z.playersAnswers(t, since, got.unshown)
		z.hide("B", false)
		z.playersAnswers(t, since, got.shown)
		for _, p := range []*person{z.ana, z.caio, z.master} {
			if saysSomebodyLeft(z.log(p)) {
				t.Errorf("%s reads a line of somebody leaving after the undo", p.name)
			}
		}
	})
	return got
}

func wantSameRemovalReads(t *testing.T, when string, touched, untouched map[string]string) {
	t.Helper()
	for what, want := range untouched {
		if touched[what] != want {
			t.Errorf("%s: %s = %s\nin the world where nobody left = %s", when, what, touched[what], want)
		}
	}
}

// withoutRoster drops the hint every change of who is in a fight has always sent everybody: an id and a mode, with no
// content, which the removal of a hidden creature and its undo send too.
func withoutRoster(heard string) string {
	return strings.Join(slices.DeleteFunc(strings.Fields(heard), func(k string) bool { return k == "encounter_changed" }), " ")
}

func TestAnUndoneRemovalOfAHiddenCreatureReadsLikeNoneToThePlayers(t *testing.T) {
	t.Parallel()
	touched, untouched := hiddenRemovalWorld(t, true), hiddenRemovalWorld(t, false)
	wantSameRemovalReads(t, "while it is hidden", touched.unshown, untouched.unshown)
	wantSameRemovalReads(t, "once it is shown", touched.shown, untouched.shown)
	for i, got := range touched.heard {
		if with, without := withoutRoster(got), withoutRoster(untouched.heard[i]); with != without {
			t.Errorf("player %d heard %q, want %q", i, with, without)
		}
	}
}
