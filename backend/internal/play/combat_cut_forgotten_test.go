package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A held roll that is forgotten before it is answered never happens, so the Cutting Words line that waited for it ends its wait: the
// master reads the die and no "(aguardando a rolagem)", the players read what they read before, and the drop is a secret event that
// says the group of the cut and nothing of the roll. One row per way a cut roll's question is forgotten.

const heldRollDroppedKind = "held_roll_dropped"

// forgottenCut is a cut roll whose question waits, and the call that forgets it.
type forgottenCut struct {
	a            *armed
	e            *playv1.Encounter
	players      readers
	bard, roller string
	forget       func(t *testing.T)
	// of names the roll the die came off in the master's line, "do ataque" when empty.
	of string
	// after and playersAfter are what the master and the players read once the question is forgotten, when the forget itself
	// takes a name off the lines; empty, the master reads the ended line and the players read what they read before.
	after, playersAfter string
}

// lines are the master's line while the question waits and once it is forgotten.
func (fc *forgottenCut) lines() (waiting, ended string) {
	of := fc.of
	if of == "" {
		of = "do ataque"
	}
	die := fc.bard + cutWords + "d6 (5) subtraído " + of
	if fc.after != "" {
		return die + " de " + fc.roller + " (aguardando a rolagem).", fc.after
	}
	return die + " de " + fc.roller + " (aguardando a rolagem).", die + " de " + fc.roller + "."
}

func (fc *forgottenCut) dropEvents(t *testing.T) int {
	t.Helper()
	return fc.a.countOf(t, `SELECT count(*) FROM session_events WHERE kind = $1`, heldRollDroppedKind)
}

// run forgets the question and checks the master's line waits before it and not after, the players' lines do not change, the master's
// delta since the number he held brings the ended line, and one drop event was written.
func (fc *forgottenCut) run(t *testing.T) {
	t.Helper()
	waiting, want := fc.lines()
	fc.a.wantCutLine(t, fc.e, "the master", fc.a.master, waiting)
	before := map[string][]string{}
	for who, u := range fc.players {
		before[who] = fc.a.cutLinesOf(t, u, fc.e)
	}
	held := fc.a.log(t, fc.a.master, fc.e).GetLastSeq()

	fc.forget(t)

	fc.a.wantCutLine(t, fc.e, "the master", fc.a.master, want)
	if got := reactionEntry(fc.a.since(t, fc.a.master, fc.e, held)).GetReactionTextPt(); got != want {
		t.Errorf("the master's delta since %d reads %q, want %q", held, got, want)
	}
	for who, u := range fc.players {
		wantLines := before[who]
		if fc.playersAfter != "" {
			wantLines = []string{fc.playersAfter}
		}
		if got := fc.a.cutLinesOf(t, u, fc.e); !slices.Equal(got, wantLines) {
			t.Errorf("%s reads %q after the forget, want %q", who, got, wantLines)
		}
	}
	if n := fc.dropEvents(t); n != 1 {
		t.Errorf("%d held_roll_dropped event(s), want one", n)
	}
}

// onTurn is Pipo's cut attack on Bardo, whose question (Lucky's) waits on his own turn.
func onTurn(t *testing.T) *forgottenCut {
	t.Helper()
	return onTurnAgainst(t, "Bardo")
}

// onTurnAgainst is onTurn with the creature Pipo attacks.
func onTurnAgainst(t *testing.T, target string) *forgottenCut {
	t.Helper()
	a, e := bardTable(t)
	heldWeaponCutOn(t, a, e, target, d20(1))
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
func onOffer(t *testing.T) (*forgottenCut, *offerStrikeTable) {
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
	return &forgottenCut{a: table.armed, e: table.e, players: players, bard: "Bardo", roller: "Pipo"}, table
}

// refusedOffer is Pipo's opportunity attack on the Goblin's rider, cut by Bardo, whose Lucky question waits. Forgetting it is the
// master's answer once the rider is down: a final refusal, which closes the question.
func refusedOffer(t *testing.T) (*forgottenCut, *offerStrikeTable) {
	t.Helper()
	table := newRiderStrikeTable(t, "Bardo")
	held, err := table.strikeOffer(t, table.caio, table.e, "Pipo", battleaxe, rider, table.offerID, d20(1))
	if err != nil || !held.GetRoll().GetHeldForReaction() {
		t.Fatalf("the offer's attack = %v, %v; want it held for Bardo", held.GetRoll(), err)
	}
	table.mustAnswer(t, table.master, table.e, table.reactorWindow(t).GetId(), cutWith(5))
	offers := table.listHeldRolls(t, table.caio)
	if len(offers) != 1 || offers[0].GetLucky() == nil {
		t.Fatalf("Pipo's questions after the cut = %v, want Lucky's", offers)
	}
	players := readers{"Pipo's player": table.caio, "Toren's player": table.ana, "Orla's player": table.bia}
	fc := &forgottenCut{a: table.armed, e: table.e, players: players, bard: "Bardo", roller: "Pipo"}
	fc.forget = func(t *testing.T) {
		t.Helper()
		loss := riderLosses[0]
		loss.lose(t, table)
		table.h.afterThePlayersChance()
		_, err := table.answerHeldRoll(t, table.master, offers[0].GetHoldId(), keepTheLuckyOne)
		loss.check(t, "the master's answer", err)
	}
	return fc, table
}

// goblinQuestion is the Goblin's attack cut by the player's bard, whose die question waits for the master.
func goblinQuestion(t *testing.T) *forgottenCut {
	t.Helper()
	a, e, _ := goblinCut(t)
	return &forgottenCut{a: a, e: e, players: a.goblinReaders(), bard: "Reator", roller: "Goblin"}
}

// removeFromCombat is the master taking a combatant out of the combat.
func (a *armed) removeFromCombat(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(%s) error = %v", label, err)
	}
}

// contestQuestion is Pipo's cut answer to the Goblin's grapple, whose Lucky question waits until the master closes the contest.
func contestQuestion(t *testing.T) *forgottenCut {
	t.Helper()
	cc := pipoAgainstBardo(t)
	pipoChecks[1].send(t, cc, 1)
	w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatal("no Cutting Words window for the contest")
	}
	cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(5))
	if offers := cc.c.listHeldRolls(t, cc.asker); len(offers) != 1 {
		t.Fatalf("Pipo's questions after the cut = %v, want Lucky's", offers)
	}
	fc := &forgottenCut{a: cc.c.armed, e: cc.c.e, players: cc.others, bard: "Bardo", roller: "Pipo", of: "do teste"}
	fc.forget = func(t *testing.T) {
		t.Helper()
		contest := cc.c.contestsOf(t)[0].GetId()
		if _, err := cc.c.closeWith(t, cc.c.master, func(r *playv1.CloseContestRequest) { r.ContestId = contest }); err != nil {
			t.Fatalf("CloseContest() error = %v", err)
		}
	}
	return fc
}

// summonedQuestion is the attack of a dire wolf that Sálvia conjured, cut by the enemy bard, whose die question waits until the
// wolf is dismissed.
func summonedQuestion(t *testing.T) *forgottenCut {
	t.Helper()
	var bardo *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.bri = a.bia.caster(t, a.campaignID, "Sálvia", "class:druid", "race:human", 5,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, nil, nil, nil,
			[]string{conjureAnimals})
		bardo = enemyBard(t, a, "Bardo")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Pensantus": 20, "Sálvia": 15, "Toren": 12}, reveal: []string{"Bardo", "Goblin"},
		at: map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Pensantus": {10, 3}, "Sálvia": {6, 7}, "Bardo": {6, 3}},
	})
	e = a.toSalvia(t, e)
	if _, err := a.summonWolves(t, a.bia, e, 12); err != nil {
		t.Fatalf("summonWolves() error = %v", err)
	}
	a.stand(t, map[string][2]int32{"Lobo atroz 1": {3, 4}})
	e = a.mustEndTurn(t, a.bia, e)
	a.giveCombatantDie(t, "Lobo atroz 1", e)
	a.mustAttack(t, a.bia, e, "Lobo atroz 1", direWolfBite, "Goblin", twoD20(10))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for the wolf: %v", a.windows(t, a.master))
	}
	a.mustAnswer(t, a.master, e, w.GetId(), typedAnswer(5))
	if offers := a.listHeldRolls(t, a.bia); len(offers) != 1 || offers[0].GetDie() == nil {
		t.Fatalf("the wolf's questions after the cut = %v, want the die's", offers)
	}
	wolf := byLabel(t, a.get(t, a.master), "Lobo atroz 1").GetCreatureId()
	players := readers{"Pensantus's player": a.ana, "Toren's player": a.caio, "Sálvia's player": a.bia}
	fc := &forgottenCut{a: a, e: e, players: players, bard: "Bardo", roller: "Lobo atroz 1"}
	// The line keeps the name of a roller that is gone.
	fc.after = "Bardo" + cutWords + "d6 (5) subtraído do ataque de Lobo atroz 1."
	fc.playersAfter = "Bardo" + cutWords + "o ataque de Lobo atroz 1 diminuiu."
	fc.forget = func(t *testing.T) { t.Helper(); a.dismissCreatureAs(t, a.bia, wolf) }
	return fc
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
		fc, _ := onOffer(t)
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.setConditions(t, fc.e, "Pipo", "condition:incapacitated") }
		return fc
	}},
	{"a refused answer", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc, _ := refusedOffer(t)
		return fc
	}},
	{"the roller is removed from the combat", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := goblinQuestion(t)
		// The line keeps the name of a roller that is gone.
		fc.after = "Reator" + cutWords + "d6 (5) subtraído do ataque de Goblin."
		fc.playersAfter = "Reator" + cutWords + "o ataque de Goblin diminuiu."
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.removeFromCombat(t, fc.e, "Goblin") }
		return fc
	}},
	{"the bard is removed and then the turn ends", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := onTurnAgainst(t, "Toren") // the target stays when the bard goes, so the question waits for the turn's end
		fc.a.removeFromCombat(t, fc.e, "Bardo")
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.mustEndTurn(t, fc.a.master, fc.e) }
		return fc
	}},
	{"the removed bard is the target", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := onTurn(t)
		fc.after = "Bardo" + cutWords + "d6 (5) subtraído do ataque de Pipo."
		fc.playersAfter = "Bardo" + cutWords + "o ataque de Pipo diminuiu."
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.removeFromCombat(t, fc.e, "Bardo") }
		return fc
	}},
	{"the window closed with its contest", contestQuestion},
	{"the creature is dismissed", summonedQuestion},
	{"the combat ends", func(t *testing.T) *forgottenCut {
		t.Helper()
		fc := goblinQuestion(t)
		fc.forget = func(t *testing.T) { t.Helper(); fc.a.endCombat(t, fc.e) }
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

// The undo never meets the drop: it takes back the action written before it.
func TestTheUndoGoesPastTheDropOfAHeldRoll(t *testing.T) {
	t.Parallel()
	t.Run("an action before the drop", func(t *testing.T) {
		t.Parallel()
		undoTheActionBeforeTheDrop(t)
	})
	t.Run("a change that drops the question and ends a concentration", func(t *testing.T) {
		t.Parallel()
		undoTheChangeThatDroppedTheQuestion(t)
	})
}

func undoTheActionBeforeTheDrop(t *testing.T) {
	t.Helper()
	fc, table := refusedOffer(t)
	before, _, _ := table.hp(t, rider)
	fc.forget(t) // the rider's defeat is the action, and the refused answer writes the drop after it
	if n := fc.dropEvents(t); n != 1 {
		t.Fatalf("%d held_roll_dropped event(s), want one", n)
	}
	table.mustUndo(t, table.e)
	if got, _, _ := table.hp(t, rider); got != before {
		t.Errorf("the rider's hit points after the undo = %d, want %d", got, before)
	}
}

// undoTheChangeThatDroppedTheQuestion takes the Goblin, concentrating, to 0 hit points while its offer's question waits, and undoes it.
func undoTheChangeThatDroppedTheQuestion(t *testing.T) {
	t.Helper()
	_, table := onOffer(t)
	table.concentrate(t, "Goblin", webSpell)
	before, _, _ := table.hp(t, "Goblin")
	conditions := byLabel(t, table.get(t, table.master), "Goblin").GetConditions()
	if _, err := table.adjustHP(t, table.e, "Goblin", damageHP(100)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints(Goblin) error = %v", err)
	}
	if got := table.storedConcentration(t, "Goblin"); got != "" {
		t.Fatalf("the Goblin at 0 hit points still concentrates on %q", got)
	}
	if n := table.countOf(t, `SELECT count(*) FROM session_events WHERE kind = $1`, heldRollDroppedKind); n != 1 {
		t.Fatalf("%d held_roll_dropped event(s), want one", n)
	}
	table.mustUndo(t, table.e)
	if got, _, _ := table.hp(t, "Goblin"); got != before {
		t.Errorf("the Goblin's hit points after the undo = %d, want %d", got, before)
	}
	if got := table.storedConcentration(t, "Goblin"); got != webSpell {
		t.Errorf("the Goblin's concentration after the undo = %q, want %q", got, webSpell)
	}
	if got := byLabel(t, table.get(t, table.master), "Goblin").GetConditions(); !slices.Equal(got, conditions) {
		t.Errorf("the Goblin's conditions after the undo = %v, want %v", got, conditions)
	}
}
