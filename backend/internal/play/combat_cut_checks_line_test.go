package play

import (
	"fmt"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// A check a bard cuts (a contest's, of either side, and a Hide) whose roller is asked has a line like an attack's: the master reads that
// the roll is awaited, with no number, and once it is settled the check's total before and after the bard's die; a player reads that the
// check went down, before and after. No contest start, answer or Hide attempt is an action UndoLastAction takes back, so the line of a
// check never goes back to waiting.

// The dice of every row: the bard's d6 shows 4; the Bardic die the roller uses (a d8) shows 4; the d20 is a 10, or a 1 that Lucky rolls
// again as a 15. So the check's total is d20 + modifier - 4, plus 4 with the die, and the line reads "total+4 → total".
const (
	cutDie = 4
	useDie = 4
)

// cutCheck is a table where a creature's check is held for a bard and then asks its roller.
type cutCheck struct {
	c      *cx
	roller string
	// bard answers the Cutting Words window, asker reads and answers the roller's question.
	bard, asker *user
	others      readers
}

// checkPath is one kind of check: send rolls it with the d20 face, and read is the roll it wrote.
type checkPath struct {
	name string
	send func(t *testing.T, cc *cutCheck, face int)
	read func(t *testing.T, cc *cutCheck) *playv1.CheckRoll
}

func initiatorRoll(t *testing.T, cc *cutCheck) *playv1.CheckRoll {
	t.Helper()
	return cc.c.contestsOf(t)[0].GetInitiatorRoll()
}

func defenderRoll(t *testing.T, cc *cutCheck) *playv1.CheckRoll {
	t.Helper()
	return cc.c.contestsOf(t)[0].GetDefenderRoll()
}

func hideRoll(t *testing.T, cc *cutCheck) *playv1.CheckRoll {
	t.Helper()
	attempts := cc.c.state(t, cc.c.master).GetHideAttempts()
	if len(attempts) != 1 {
		t.Fatalf("hide attempts = %d, want 1", len(attempts))
	}
	return attempts[0].GetRoll()
}

// respondAs has u answer the contest that waits, with the d20 the roller gives.
func respondAs(t *testing.T, cc *cutCheck, u *user, face int) {
	t.Helper()
	if _, err := cc.c.respond(t, u, cc.c.contestsOf(t)[0].GetId(), playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, face); err != nil {
		t.Fatalf("RespondContest() error = %v", err)
	}
}

// pipoChecks are the checks of Pipo, a player's halfling, that the enemy bard cuts.
var pipoChecks = []checkPath{
	{"a contest he starts", func(t *testing.T, cc *cutCheck, face int) {
		t.Helper()
		if _, err := cc.c.grapple(t, cc.c.caio, "Pipo", "Goblin", face); err != nil {
			t.Fatalf("StartContest() error = %v", err)
		}
	}, initiatorRoll},
	{"a contest he answers", func(t *testing.T, cc *cutCheck, face int) {
		t.Helper()
		cc.c.advance(t, "Goblin")
		if _, err := cc.c.grapple(t, cc.c.master, "Goblin", "Pipo", 10); err != nil {
			t.Fatalf("the Goblin's grapple error = %v", err)
		}
		respondAs(t, cc, cc.c.caio, face)
	}, defenderRoll},
	{"a Hide", func(t *testing.T, cc *cutCheck, face int) {
		t.Helper()
		if _, err := cc.c.hide(t, cc.c.caio, "Pipo", contestrule.ActionHide, face); err != nil {
			t.Fatalf("Hide() error = %v", err)
		}
	}, hideRoll},
}

// pipoAgainstBardo is Pipo (Caio's) with the Goblin next to him and the enemy lore bard Bardo, who is asked about checks too.
func pipoAgainstBardo(t *testing.T) *cutCheck {
	t.Helper()
	fighter := &rulesv1.AbilityScores{Strength: 16, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10}
	var bardo *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Pipo", "class:fighter", "race:halfling", 2, fighter, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Orla", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:bard", 3, "subclass:lore")},
			WeaponKeys: []string{rapier}, CuttingWordsAsk: charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL,
		}}}
		res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
			CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: "Bardo", Sheet: sheet,
		}))
		if err != nil {
			t.Fatalf("CreateCharacter(Bardo) error = %v", err)
		}
		bardo = res.Msg.GetCharacter()
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Pipo": 20, "Toren": 14, "Orla": 10}, reveal: []string{"Bardo", "Goblin"},
		at: map[string][2]int32{"Pipo": {4, 3}, "Toren": {3, 4}, "Orla": {6, 6}, "Goblin": {3, 3}, "Bardo": {4, 4}},
	})
	return &cutCheck{c: &cx{armed: a, e: e}, roller: "Pipo", bard: a.master, asker: a.caio, others: a.bardTableReaders()}
}

// run rolls the check, has the bard cut it and the roller answer, and checks the lines every reader has before and after.
func (cc *cutCheck) run(t *testing.T, p checkPath, face int, answer func(*playv1.AnswerHeldRollRequest), queued []int, d20, extra int) {
	t.Helper()
	p.send(t, cc, face)
	w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for %s", p.name)
	}
	cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(cutDie))
	bard := w.GetReactorLabel()
	offers := cc.c.listHeldRolls(t, cc.asker)
	if len(offers) != 1 {
		t.Fatalf("the roller's questions = %v, want one", offers)
	}
	players := fmt.Sprintf("%s%so teste de %s diminuiu.", bard, cutWords, cc.roller)
	cc.c.wantLines(t, cc.c.e, cc.others,
		fmt.Sprintf("%s%sd6 (%d) subtraído do teste de %s (aguardando a rolagem).", bard, cutWords, cutDie, cc.roller), players)
	cc.c.h.roller.queue(queued...)
	if _, err := cc.c.answerHeldRoll(t, cc.asker, offers[0].GetHoldId(), answer); err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
	roll := p.read(t, cc)
	total := d20 + int(roll.GetModifier()) - cutDie + extra
	if int(roll.GetTotal()) != total {
		t.Fatalf("the check = %v, want the d20 %d, less %d, plus %d: a total of %d", roll, d20, cutDie, extra, total)
	}
	cc.c.wantLines(t, cc.c.e, cc.others,
		fmt.Sprintf("%s%sd6 (%d) subtraído do teste de %s: %d → %d.", bard, cutWords, cutDie, cc.roller, total+cutDie, total), players)
}

func TestACutCheckLineWaitsForTheLuckyAnswerAndReadsTheTotals(t *testing.T) {
	t.Parallel()
	for _, p := range pipoChecks {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			cc := pipoAgainstBardo(t)
			cc.run(t, p, 1, luckyAnswer(15), nil, 15, 0)
		})
	}
}

func TestACutCheckLineWaitsForTheBardicDieAndReadsTheTotals(t *testing.T) {
	t.Parallel()
	for _, p := range pipoChecks {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			cc := pipoAgainstBardo(t)
			cc.c.giveCombatantDie(t, "Pipo", cc.c.e)
			cc.run(t, p, 10, dieAnswer(true), []int{useDie}, 10, useDie)
		})
	}
}

// runUnasked rolls the check of a creature of the master's, has the bard cut it and checks the lines: no question follows.
func (cc *cutCheck) runUnasked(t *testing.T, p checkPath, face int) {
	t.Helper()
	p.send(t, cc, face)
	w := cc.c.windowOf(t, cc.bard, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window for %s", p.name)
	}
	cc.c.mustAnswer(t, cc.bard, cc.c.e, w.GetId(), typedAnswer(cutDie))
	bard := w.GetReactorLabel()
	if offers := cc.c.listHeldRolls(t, cc.asker); len(offers) != 0 {
		t.Fatalf("the questions of a creature's check = %v, want none", offers)
	}
	roll := p.read(t, cc)
	total := face + int(roll.GetModifier()) - cutDie
	if int(roll.GetTotal()) != total {
		t.Fatalf("the check = %v, want the d20 %d less %d: a total of %d", roll, face, cutDie, total)
	}
	cc.c.wantLines(t, cc.c.e, cc.others,
		fmt.Sprintf("%s%sd6 (%d) subtraído do teste de %s: %d → %d.", bard, cutWords, cutDie, cc.roller, total+cutDie, total),
		fmt.Sprintf("%s%so teste de %s diminuiu.", bard, cutWords, cc.roller))
}

// The check of a creature of the master's, cut by a player's bard, asks nothing: its line has the numbers at once for the
// master, and the bard's player reads no more than the others do.
func TestACutCheckLineOfACreaturesCheckHasTheNumbersAtOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path checkPath
		hob  bool
	}{
		{checkPath{"the Hobgoblin's contest", func(t *testing.T, cc *cutCheck, face int) {
			t.Helper()
			cc.c.advance(t, cc.roller)
			if _, err := cc.c.grapple(t, cc.c.master, cc.roller, "Toren", face); err != nil {
				t.Fatalf("StartContest() error = %v", err)
			}
		}, initiatorRoll}, true},
		{checkPath{"the Hobgoblin's answer", func(t *testing.T, cc *cutCheck, face int) {
			t.Helper()
			if _, err := cc.c.grapple(t, cc.c.caio, "Toren", cc.roller, 10); err != nil {
				t.Fatalf("StartContest(Toren) error = %v", err)
			}
			respondAs(t, cc, cc.c.master, face)
		}, defenderRoll}, true},
		{checkPath{"the Goblin's Hide", func(t *testing.T, cc *cutCheck, face int) {
			t.Helper()
			cc.c.advance(t, cc.roller)
			if _, err := cc.c.hide(t, cc.c.master, cc.roller, contestrule.ActionHide, face); err != nil {
				t.Fatalf("Hide() error = %v", err)
			}
		}, hideRoll}, false},
	} {
		t.Run(tc.path.name, func(t *testing.T) {
			t.Parallel()
			c := cuttingArena(t, charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL)
			roller := "Goblin"
			if tc.hob {
				roller = c.hob
			}
			cc := &cutCheck{c: c, roller: roller, bard: c.bia, asker: c.master, others: readers{"the bard's player": c.bia, "Toren's player": c.caio, "Pensantus's player": c.ana}}
			cc.runUnasked(t, tc.path, 10)
		})
	}
}
