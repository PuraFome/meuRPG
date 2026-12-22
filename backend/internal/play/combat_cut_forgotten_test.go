package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A held roll that is forgotten before it is answered never happens, so the Cutting Words line that waited for it ends its wait: the
// master reads the die and no "(aguardando a rolagem)", the players read what they read before, and the drop is a secret event that
// says the group of the cut and nothing of the roll. One row per way a cut roll's question is forgotten.

const heldRollDroppedKind = "held_roll_dropped"

func neverRolledLine(bard, roller string) string {
	return bard + cutWords + "d6 (5) subtraído do ataque de " + roller + "."
}

// forgottenCut is a cut roll whose question waits, and the call that forgets it.
type forgottenCut struct {
	a            *armed
	e            *playv1.Encounter
	players      readers
	bard, roller string
	forget       func(t *testing.T)
	// endedByCombat says the combat's end ends the lines itself, so the forget writes no event: its windows are discarded first.
	endedByCombat bool
}

func (fc *forgottenCut) dropEvents(t *testing.T) int {
	t.Helper()
	return fc.a.countOf(t, `SELECT count(*) FROM session_events WHERE kind = $1`, heldRollDroppedKind)
}

// run forgets the question and checks the master's line waits before it and not after, the players' lines do not change, the master's
// delta since the number he held brings the ended line, and one drop event was written.
func (fc *forgottenCut) run(t *testing.T) {
	t.Helper()
	waiting := fc.bard + cutWords + "d6 (5) subtraído do ataque de " + fc.roller + " (aguardando a rolagem)."
	fc.a.wantCutLine(t, fc.e, "the master", fc.a.master, waiting)
	before := map[string][]string{}
	for who, u := range fc.players {
		before[who] = fc.a.cutLinesOf(t, u, fc.e)
	}
	held := fc.a.log(t, fc.a.master, fc.e).GetLastSeq()

	fc.forget(t)

	want := neverRolledLine(fc.bard, fc.roller)
	fc.a.wantCutLine(t, fc.e, "the master", fc.a.master, want)
	if got := reactionEntry(fc.a.since(t, fc.a.master, fc.e, held)).GetReactionTextPt(); got != want {
		t.Errorf("the master's delta since %d reads %q, want %q", held, got, want)
	}
	for who, u := range fc.players {
		if got := fc.a.cutLinesOf(t, u, fc.e); !slices.Equal(got, before[who]) {
			t.Errorf("%s reads %q after the forget, want the %q of before", who, got, before[who])
		}
	}
	wantDrops := 1
	if fc.endedByCombat {
		wantDrops = 0
	}
	if n := fc.dropEvents(t); n != wantDrops {
		t.Errorf("%d held_roll_dropped event(s), want %d", n, wantDrops)
	}
}

// onTurn is Pipo's cut attack on Bardo, whose question (Lucky's) waits on his own turn.
func onTurn(t *testing.T) *forgottenCut {
	t.Helper()
	a, e := bardTable(t)
	heldWeaponCut(t, a, e, d20(1))
	return &forgottenCut{a: a, e: e, players: a.bardTableReaders(), bard: "Bardo", roller: "Pipo"}
}

// spentOnTurn is onTurn with the Inspiration spent on the attack, its question of an earlier round, and the next attack of Pipo's,
// which spends the Inspiration again or not.
func spentOnTurn(t *testing.T, spendAgain bool) *forgottenCut {
	t.Helper()
	a, e := bardTable(t)
	f := favorFightOf(t, a, e)
	f.give(t, a.toren)
	offer := heldWeaponCut(t, a, e, func(r *playv1.RollAttackRequest) { r.D20Faces, r.SpendFavor = []int32{1, 1}, true })
	f.ofAnEarlierRound(t, offer.GetHoldId())
	fc := &forgottenCut{a: a, e: e, players: a.bardTableReaders(), bard: "Bardo", roller: "Pipo"}
	fc.forget = func(t *testing.T) {
		t.Helper()
		a.mustAttack(t, a.caio, e, "Pipo", battleaxe, "Bardo", func(r *playv1.RollAttackRequest) {
			r.D20Faces, r.SpendFavor = []int32{12}, spendAgain
			if spendAgain {
				r.D20Faces = []int32{12, 13}
			}
		})
		if want := map[bool]int{false: 1, true: 0}[spendAgain]; f.rows(t) != want {
			t.Errorf("Inspiration rows = %d, want %d: given back once, then spent only by a roll that asks for it", f.rows(t), want)
		}
	}
	return fc
}

// onOffer is Pipo's opportunity attack on the Goblin, cut by Bardo, whose Lucky question waits off Pipo's turn.
func onOffer(t *testing.T) (*forgottenCut, *offerStrikeTable, string) {
	t.Helper()
	table := newOfferStrikeTable(t, "Bardo")
	held, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, "Goblin", table.offerID, d20(1))
	if err != nil || !held.GetRoll().GetHeldForReaction() {
		t.Fatalf("the offer's attack = %v, %v; want it held for Bardo", held.GetRoll(), err)
	}
	table.mustAnswer(t, table.master, table.e, table.reactorWindow(t).GetId(), cutWith(5))
	offers := table.listHeldRolls(t, table.caio)
	if len(offers) != 1 || offers[0].GetLucky() == nil {
		t.Fatalf("Pipo's questions after the cut = %v, want Lucky's", offers)
	}
	players := readers{"Pipo's player": table.caio, "Toren's player": table.ana, "Orla's player": table.bia}
	return &forgottenCut{a: table.armed, e: table.e, players: players, bard: "Bardo", roller: "Pipo"}, table, offers[0].GetHoldId()
}

// goblinQuestion is the Goblin's attack cut by the player's bard, whose die question waits for the master.
func goblinQuestion(t *testing.T) *forgottenCut {
	t.Helper()
	a, e, _ := goblinCut(t)
	return &forgottenCut{a: a, e: e, players: a.goblinReaders(), bard: "Reator", roller: "Goblin"}
}

var forgetPaths = []struct {
	name  string
	table func(t *testing.T) *forgottenCut
}{
	{"the round turned and the roller rolls again", func(t *testing.T) *forgottenCut {
		t.Helper()
		return spentOnTurn(t, false)
	}},
	{"the spend of the Inspiration forgets it", func(t *testing.T) *forgottenCut {
		t.Helper()
		return spentOnTurn(t, true)
	}},
	{"the master ends the turn", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := onTurn(t)
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.mustEndTurn(t, fc.a.master, fc.e) }
		return fc
	}},
	{"the offer is pruned", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc, _, _ := onOffer(t)
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.setConditions(t, fc.e, "Pipo", "condition:incapacitated") }
		return fc
	}},
	{"a refused answer", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc, table, hold := onOffer(t)
		setHidden(t, table.armed, table.e, "Goblin", true)
		fc.forget = func(t *testing.T) {
			t.Helper()
			_, err := table.answerHeldRoll(t, table.caio, hold, luckyAnswer(15))
			wantCode(t, "the answer of an offer on a hidden mover", err, connect.CodeNotFound)
		}
		return fc
	}},
	{"the roller is removed from the combat", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := goblinQuestion(t)
		fc.forget = func(t *testing.T) {
			t.Helper()
			if _, err := fc.a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
				CampaignId: fc.a.campaignID, EncounterId: fc.e.GetId(), CombatantId: fc.a.id(t, "Goblin"), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("RemoveCombatant() error = %v", err)
			}
		}
		return fc
	}},
	{"the combat ends", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := goblinQuestion(t)
		fc.forget, fc.endedByCombat = func(t *testing.T) { t.Helper(); fc.a.endCombat(t, fc.e) }, true
		return fc
	}},
}

func TestAForgottenHeldRollEndsTheWaitOfItsCutLine(t *testing.T) {
	t.Parallel()
	for _, p := range forgetPaths {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			p.table(t).run(t)
		})
	}
}

func TestAForgottenHeldRollEndsTheLinesOfBothCutters(t *testing.T) {
	t.Parallel()
	tb := enemyBards(t)
	tb.a.mustAttack(t, tb.a.caio, tb.e, "Pipo", battleaxe, "Bardo", d20(1))
	cutters := []string{tb.cut(t, tb.a.master, typedAnswer(5)), tb.cut(t, tb.a.master, typedAnswer(3))}
	tb.a.mustEndTurn(t, tb.a.master, tb.e)
	for i, die := range []string{"5", "3"} {
		want := cutters[i] + cutWords + "d6 (" + die + ") subtraído do ataque de Pipo."
		tb.wantLine(t, "the master", tb.a.master, cutters[i], want)
	}
	for who, u := range tb.others {
		for i := range cutters {
			tb.wantLine(t, who, u, cutters[i], bardCut{bard: cutters[i]}.playersWaiting("Pipo"))
		}
	}
}

// Nothing is written for a forgotten hold that no die came off, nor for one that was answered already.
func TestAForgottenHoldNobodyCutOrThatWasAnsweredWritesNothing(t *testing.T) {
	t.Parallel()
	t.Run("nobody cut it", func(t *testing.T) {
		t.Parallel()
		a, e := bardTable(t)
		a.giveCombatantDie(t, "Pipo", e)
		a.mustAttack(t, a.caio, e, "Pipo", battleaxe, "Bardo", d20(10))
		w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
		a.mustAnswer(t, a.master, e, w.GetId(), passAnswer)
		if n := len(a.listHeldRolls(t, a.caio)); n != 1 {
			t.Fatalf("Pipo's questions = %d, want the die's", n)
		}
		a.mustEndTurn(t, a.master, e)
		wantNoDrop(t, a)
	})
	t.Run("it was answered", func(t *testing.T) {
		t.Parallel()
		fc := goblinQuestion(t)
		offers := fc.a.listHeldRolls(t, fc.a.master)
		if _, err := fc.a.answerHeldRoll(t, fc.a.master, offers[0].GetHoldId(), dieAnswer(false)); err != nil {
			t.Fatalf("AnswerHeldRoll() error = %v", err)
		}
		fc.a.endCombat(t, fc.e)
		wantNoDrop(t, fc.a)
	})
}

func wantNoDrop(t *testing.T, a *armed) {
	t.Helper()
	if n := a.countOf(t, `SELECT count(*) FROM session_events WHERE kind = $1`, heldRollDroppedKind); n != 0 {
		t.Errorf("%d held_roll_dropped event(s), want none", n)
	}
}

// The undo goes past the drop to the action before it: there is nothing of the drop to take back.
func TestTheUndoGoesPastTheDropOfAHeldRoll(t *testing.T) {
	t.Parallel()
	enc := "enc"
	recent := []playdb.ListRecentSessionEventsRow{
		{ID: "drop", Seq: 2, Kind: heldRollDroppedKind, EncounterID: &enc, Payload: []byte(`{"round":1,"secret":true}`)},
		{ID: "attack", Seq: 1, Kind: eventAttackRolled, EncounterID: &enc, Payload: []byte(`{"round":1}`)},
	}
	if last, ok := lastAction(recent, enc); !ok || last.ID != "attack" {
		t.Errorf("lastAction() = %q, %v; want the attack before the drop", last.ID, ok)
	}
}
