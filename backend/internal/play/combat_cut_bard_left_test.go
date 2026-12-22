package play

import (
	"fmt"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A bard who cut a roll and leaves the combat before the roll is written changes nothing about the die: it stays off the roll, the
// line is completed with it under "Alguém", and a second bard answers as before (RN-31; SRD 5.1, "Cutting Words").

// goneBard is the name a line reads once its bard's combatant is gone.
const goneBard = "Alguém"

// contestOfTheGoblin has the Goblin grapple Toren with a d20 of 10.
func contestOfTheGoblin(t *testing.T, tb *twoBards) {
	t.Helper()
	c := &cx{armed: tb.a, e: tb.e}
	if _, err := c.grapple(t, tb.a.master, "Goblin", "Toren", 10); err != nil {
		t.Fatalf("the Goblin's grapple error = %v", err)
	}
}

// goblinRoll is one kind of roll of the Goblin's that both bards cut.
type goblinRoll struct {
	name string
	// roll makes the roll, which waits for the two bards' answers.
	roll func(t *testing.T, tb *twoBards)
	// dice are the first and the second bard's.
	dice [2]int32
	// check reads what every reader has of the cut lines once the roll is written, and the roll itself: cuts name each
	// bard and die, with no totals.
	check func(t *testing.T, tb *twoBards, cuts []bardCut)
}

var goblinAttackRoll = goblinRoll{
	name: "an attack", dice: [2]int32{5, 3},
	roll: func(t *testing.T, tb *twoBards) {
		t.Helper()
		tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(8))
	},
	check: func(t *testing.T, tb *twoBards, cuts []bardCut) {
		t.Helper()
		total := 12 // 8 + 4 against armor class 12: every die taken off makes it a miss
		for i := range cuts {
			cuts[i].before, cuts[i].after = total, total-int(cuts[i].die)
			total = cuts[i].after
		}
		tb.wantDone(t, "errou", cuts...)
		if n := tb.a.countOf(t, `SELECT count(*) FROM pending_damages`); n != 0 {
			t.Errorf("%d pending damage(s), want none: the dice are off the attack", n)
		}
	},
}

var goblinDamageRoll = goblinRoll{
	name: "a damage", dice: [2]int32{2, 1},
	roll: func(t *testing.T, tb *twoBards) {
		t.Helper()
		tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(19))
		tb.cut(t, tb.a.ana, passAnswer)
		tb.cut(t, tb.a.bia, passAnswer)
		tb.a.mustDamage(t, tb.a.master, tb.e, tb.a.firstPending(t), typedDamage(6))
	},
	check: func(t *testing.T, tb *twoBards, cuts []bardCut) {
		t.Helper()
		amount := 8 // the typed 6 and +2
		for _, c := range cuts {
			after := amount - int(c.die)
			tb.wantLine(t, "the master", tb.a.master, c.bard, fmt.Sprintf("%s%sd6 (%d) subtraído da jogada de dano de Goblin: %d → %d.", c.bard, cutWords, c.die, amount, after))
			for who, u := range tb.others {
				tb.wantLine(t, who, u, c.bard, c.bard+cutWords+"o dano de Goblin diminuiu.")
			}
			amount = after
		}
		if status, got := tb.a.pendingOf(t, tb.a.firstPending(t)); status != "rolled" || int(got) != amount {
			t.Errorf("the pending damage = %s for %d, want rolled for %d", status, got, amount)
		}
	},
}

var goblinCheckRoll = goblinRoll{
	name: "a check", dice: [2]int32{5, 3},
	roll: contestOfTheGoblin,
	check: func(t *testing.T, tb *twoBards, cuts []bardCut) {
		t.Helper()
		roll := (&cx{armed: tb.a, e: tb.e}).contestsOf(t)[0].GetInitiatorRoll()
		total := 10 + int(roll.GetModifier())
		for _, c := range cuts {
			after := total - int(c.die)
			tb.wantLine(t, "the master", tb.a.master, c.bard, fmt.Sprintf("%s%sd6 (%d) subtraído do teste de Goblin: %d → %d.", c.bard, cutWords, c.die, total, after))
			for who, u := range tb.others {
				tb.wantLine(t, who, u, c.bard, c.bard+cutWords+"o teste de Goblin diminuiu.")
			}
			total = after
		}
		if int(roll.GetTotal()) != total {
			t.Errorf("the check's total = %d, want %d: the dice are off it", roll.GetTotal(), total)
		}
	},
}

// firstBardCutsAndLeaves makes the roll, has Reator (Ana's) cut it and takes Reator out of the combat.
func firstBardCutsAndLeaves(t *testing.T, tb *twoBards, r goblinRoll) bardCut {
	t.Helper()
	r.roll(t, tb)
	bard := tb.cut(t, tb.a.ana, typedAnswer(r.dice[0]))
	tb.a.removeFromCombat(t, tb.e, bard)
	return bardCut{bard: goneBard, die: r.dice[0]}
}

func TestTheDieOfABardWhoLeftStaysOffWhenTheSecondBardAnswers(t *testing.T) {
	t.Parallel()
	for _, r := range []goblinRoll{goblinAttackRoll, goblinDamageRoll, goblinCheckRoll} {
		for _, secondCuts := range []bool{false, true} {
			t.Run(r.name+map[bool]string{false: ", the second passes", true: ", the second cuts"}[secondCuts], func(t *testing.T) {
				t.Parallel()
				tb := playerBards(t)
				cuts := []bardCut{firstBardCutsAndLeaves(t, tb, r)}
				if secondCuts {
					cuts = append(cuts, bardCut{bard: tb.cut(t, tb.a.bia, typedAnswer(r.dice[1])), die: r.dice[1]})
				} else {
					tb.cut(t, tb.a.bia, passAnswer)
				}
				r.check(t, tb, cuts)
			})
		}
	}
}

// The Goblin holds a Bardic die, so the master is asked about the attack once both bards answered.
func TestTheDieOfABardWhoLeftBeforeTheRollersAnswerStaysOff(t *testing.T) {
	t.Parallel()
	for _, secondAnswersFirst := range []bool{false, true} {
		t.Run(map[bool]string{false: "leaves before the second bard answers", true: "leaves after the second bard passed"}[secondAnswersFirst], func(t *testing.T) {
			t.Parallel()
			tb := playerBards(t)
			tb.a.giveCombatantDie(t, "Goblin", tb.e)
			goblinAttackRoll.roll(t, tb)
			bard := tb.cut(t, tb.a.ana, typedAnswer(5))
			if secondAnswersFirst {
				tb.cut(t, tb.a.bia, passAnswer)
				tb.a.removeFromCombat(t, tb.e, bard)
			} else {
				tb.a.removeFromCombat(t, tb.e, bard)
				tb.wantWaiting(t, bardCut{bard: goneBard, die: 5})
				tb.cut(t, tb.a.bia, passAnswer)
			}
			tb.wantWaiting(t, bardCut{bard: goneBard, die: 5})
			tb.answerGoblin(t)
			goblinAttackRoll.check(t, tb, []bardCut{{bard: goneBard, die: 5}})
		})
	}
}

// Pipo is asked about Lucky on each kind of check; Bardo, who cut it, leaves before the answer.
func TestTheDieOfABardWhoLeftStaysOffTheCheckThatAsksItsRoller(t *testing.T) {
	t.Parallel()
	for _, p := range pipoChecks {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			cc := pipoAgainstBardo(t)
			p.send(t, cc, 1)
			w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
			if w == nil {
				t.Fatalf("no Cutting Words window for %s", p.name)
			}
			cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(cutDie))
			cc.c.removeFromCombat(t, cc.c.e, w.GetReactorLabel())
			offers := cc.c.listHeldRolls(t, cc.asker)
			if len(offers) != 1 {
				t.Fatalf("the roller's questions = %v, want one", offers)
			}
			if _, err := cc.c.answerHeldRoll(t, cc.asker, offers[0].GetHoldId(), luckyAnswer(15)); err != nil {
				t.Fatalf("AnswerHeldRoll() error = %v", err)
			}
			roll := p.read(t, cc)
			total := 15 + int(roll.GetModifier()) - cutDie
			if int(roll.GetTotal()) != total {
				t.Errorf("the check's total = %d, want %d: the bard's die is off it", roll.GetTotal(), total)
			}
			cc.c.wantLines(t, cc.c.e, cc.others,
				fmt.Sprintf("%s%sd6 (%d) subtraído do teste de Pipo: %d → %d.", goneBard, cutWords, cutDie, total+cutDie, total),
				goneBard+cutWords+"o teste de Pipo diminuiu.")
		})
	}
}

// The removal of the bard is the last change, so its answer is out of the undo's reach; the undo of what comes after it opens
// no window for the bard who is gone.
func TestTheUndoAfterABardLeftOpensNoWindowOfTheirs(t *testing.T) {
	t.Parallel()
	tb := playerBards(t)
	firstBardCutsAndLeaves(t, tb, goblinAttackRoll)
	if id := tb.a.log(t, tb.a.master, tb.e).GetUndoableEventId(); id != "" {
		t.Errorf("the undoable event after the removal = %q, want none", id)
	}
	tb.cut(t, tb.a.bia, passAnswer)
	tb.a.undoLast(t, tb.e)
	if w := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS); w != nil && w.GetReactorLabel() != "Brisa" {
		t.Errorf("after the undo, a Cutting Words window of %q is open, want none of the bard who left", w.GetReactorLabel())
	}
}

// twoCounterMages is Pensantus casting Acid Arrow at the Goblin, seen by two wizards of the master's who have Counterspell.
func twoCounterMages(t *testing.T) *twoBards {
	t.Helper()
	var mago, maga *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{acidArrow}, []string{acidArrow})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
		mago, maga = counterMage(t, a, "Mago"), counterMage(t, a, "Maga")
	})
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: mago.GetId()}, {CharacterId: maga.GetId()}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3, 2, 1},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Mago", "Maga", "Goblin"},
		at: map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Mago": {5, 5}, "Maga": {6, 5}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	return &twoBards{a: a, e: a.passTo(t, e, "Pensantus"), roller: "Pensantus", others: a.spellReaders()}
}

// A Counterspell that took keeps its effect when its caster leaves while a second wizard decides.
func TestACounterspellOfACasterWhoLeftStaysTaken(t *testing.T) {
	t.Parallel()
	tb := twoCounterMages(t)
	if _, err := tb.a.castKey(t, tb.a.ana, tb.e, "Pensantus", acidArrow, slotOfLevel(2), tb.a.at(t, "Goblin"), d20Face(19), newKey()); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	first := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if first == nil {
		t.Fatal("no Counterspell window")
	}
	tb.counter(t)
	tb.a.removeFromCombat(t, tb.e, first.GetReactorLabel())
	second := tb.a.windowOf(t, tb.a.master, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL)
	if second == nil || second.GetId() == first.GetId() {
		t.Fatalf("the window after the removal = %v, want the second wizard's", second)
	}
	tb.a.mustAnswer(t, tb.a.master, tb.e, second.GetId(), passAnswer)
	if n := tb.a.countOf(t, `SELECT count(*) FROM pending_damages`); n != 0 {
		t.Errorf("%d pending damage(s), want none: the spell was countered", n)
	}
}
