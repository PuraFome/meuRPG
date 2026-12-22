package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// Two bards who cut the same roll each have a line of their own, and both are completed by that one roll: the master reads each
// die taken off in the order the bards answered (T → T-r1, then T-r1 → T-r1-r2, both with the outcome the roll ended with), a
// player the same outcome word as the roll's own line and no number.

// twoBards is a table whose roller two bards cut, and the players who read its log.
type twoBards struct {
	a      *armed
	e      *playv1.Encounter
	roller string
	others readers
}

// bardCut is what one bard's line says once the roll is done: the die and the total before and after it.
type bardCut struct {
	bard          string
	die           int32
	before, after int
}

const cutWords = " usou Palavras de Interrupção: "

func (c bardCut) waiting(roller string) string {
	return fmt.Sprintf("%s%sd6 (%d) subtraído do ataque de %s (aguardando a rolagem).", c.bard, cutWords, c.die, roller)
}

func (c bardCut) done(roller, outcome string) string {
	return fmt.Sprintf("%s%sd6 (%d) subtraído do ataque de %s: %d → %d contra CA 12: %s.", c.bard, cutWords, c.die, roller, c.before, c.after, outcome)
}

// playersDone is the players' line of a finished roll: "errou" or "ainda acertou", the outcome of the whole roll.
func (c bardCut) playersDone(roller, outcome string) string {
	if outcome == "acertou" {
		outcome = "ainda acertou"
	}
	return fmt.Sprintf("%s%so ataque de %s %s.", c.bard, cutWords, roller, outcome)
}

func (c bardCut) playersWaiting(roller string) string {
	return fmt.Sprintf("%s%so ataque de %s diminuiu.", c.bard, cutWords, roller)
}

// linesOf are the Cutting Words lines of the bard u reads.
func (tb *twoBards) linesOf(t *testing.T, u *user, bard string) []string {
	t.Helper()
	return slices.DeleteFunc(tb.a.cutLinesOf(t, u, tb.e), func(l string) bool { return !strings.HasPrefix(l, bard+cutWords) })
}

func (tb *twoBards) wantLine(t *testing.T, who string, u *user, bard, want string) {
	t.Helper()
	if got := tb.linesOf(t, u, bard); len(got) != 1 || got[0] != want {
		t.Errorf("%s reads %q of %s, want [%q]", who, got, bard, want)
	}
}

// wantWaiting checks every reader reads each cut as waiting for the roll.
func (tb *twoBards) wantWaiting(t *testing.T, cuts ...bardCut) {
	t.Helper()
	for _, c := range cuts {
		tb.wantLine(t, "the master", tb.a.master, c.bard, c.waiting(tb.roller))
		for who, u := range tb.others {
			tb.wantLine(t, who, u, c.bard, c.playersWaiting(tb.roller))
		}
	}
}

// wantDone checks every reader reads each cut completed with the outcome of the whole roll.
func (tb *twoBards) wantDone(t *testing.T, outcome string, cuts ...bardCut) {
	t.Helper()
	for _, c := range cuts {
		tb.wantLine(t, "the master", tb.a.master, c.bard, c.done(tb.roller, outcome))
		for who, u := range tb.others {
			tb.wantLine(t, who, u, c.bard, c.playersDone(tb.roller, outcome))
		}
	}
}

// cut answers the Cutting Words window u reads and returns the label of the bard whose window it was.
func (tb *twoBards) cut(t *testing.T, u *user, set func(*playv1.AnswerReactionRequest)) string {
	t.Helper()
	w := tb.a.windowOf(t, u, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
	if w == nil {
		t.Fatalf("no Cutting Words window: %v", tb.a.windows(t, tb.a.master))
	}
	tb.a.mustAnswer(t, u, tb.e, w.GetId(), set)
	return w.GetReactorLabel()
}

// --- the tables ---

// bardFor is a lore bard of the player u who is asked about damage rolls too.
func bardFor(t *testing.T, a *armed, u *user, name string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:bard", 3, "subclass:lore")},
		WeaponKeys: []string{rapier}, CuttingWordsAsk: charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL,
	}}}
	res, err := u.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_PLAYER, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// playerBards is the two players' bards, Reator (Ana's) and Brisa (Bia's), with Toren (Caio's) next to the master's Goblin, on the
// Goblin's turn.
func playerBards(t *testing.T) *twoBards {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = bardFor(t, a, a.ana, "Reator")
		a.bri = bardFor(t, a, a.bia, "Brisa")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Toren": 18, "Reator": 10, "Brisa": 1}, reveal: []string{"Goblin"},
		at: map[string][2]int32{"Toren": {3, 3}, "Goblin": {4, 3}, "Reator": {4, 4}, "Brisa": {5, 4}},
	})
	e = a.passTo(t, e, "Goblin")
	return &twoBards{a: a, e: e, roller: "Goblin", others: a.goblinReaders()}
}

// goblinTwice holds the Goblin's attack on Toren (8 + 4 = 12) and cuts it by 5 (Reator) and 3 (Brisa). It returns the two cuts of the
// total: 12 → 7 → 4. A Goblin with a die is then asked about it.
func goblinTwice(t *testing.T, tb *twoBards) (first, second bardCut) {
	t.Helper()
	tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(8))
	first = bardCut{bard: tb.cut(t, tb.a.ana, typedAnswer(5)), die: 5, before: 12, after: 7}
	tb.wantWaiting(t, first)
	second = bardCut{bard: tb.cut(t, tb.a.bia, typedAnswer(3)), die: 3, before: 7, after: 4}
	return first, second
}

// enemyBard is a lore bard of the master's, under its own name.
func enemyBard(t *testing.T, a *armed, name string) *charactersv1.Character {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: abilities(10, 14, 12, 10, 16), RaceKey: "race:human",
		Classes: []*charactersv1.ClassLevel{classLevel("class:bard", 3, "subclass:lore")}, WeaponKeys: []string{rapier},
	}}}
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(%s) error = %v", name, err)
	}
	return res.Msg.GetCharacter()
}

// enemyBards is bardTable with a second enemy bard: Pipo, a halfling of Caio's whose battleaxe adds 5, against Bardo and Trova (armor
// class 12), on Pipo's turn.
func enemyBards(t *testing.T) *twoBards {
	t.Helper()
	fighter := &rulesv1.AbilityScores{Strength: 16, Dexterity: 12, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10}
	var bardo, trova *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Pipo", "class:fighter", "race:halfling", 2, fighter, []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Orla", "class:fighter", "race:human", 2, fighter, []string{battleaxe}, nil)
		bardo, trova = enemyBard(t, a, "Bardo"), enemyBard(t, a, "Trova")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: trova.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Pipo": 20, "Toren": 14, "Orla": 10}, reveal: []string{"Bardo", "Trova"},
		at: map[string][2]int32{"Pipo": {4, 3}, "Toren": {3, 4}, "Orla": {5, 3}, "Bardo": {4, 4}, "Trova": {5, 4}},
	})
	return &twoBards{a: a, e: e, roller: "Pipo", others: a.bardTableReaders()}
}

// enemyBardsAgainstASpell is Pensantus (a gnome, Ana's) with the spell prepared, to cast at Bardo, with Trova beside him.
func enemyBardsAgainstASpell(t *testing.T, spell string) *twoBards {
	t.Helper()
	var bardo, trova *charactersv1.Character
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, scores16(), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt},
			[]string{spell}, []string{spell})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:human", 2, scores16(), []string{rapier}, nil)
		bardo, trova = enemyBard(t, a, "Bardo"), enemyBard(t, a, "Trova")
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: bardo.GetId()}, {CharacterId: trova.GetId()}}, npcRolls: []int{3, 2},
		players: map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1}, reveal: []string{"Bardo", "Trova"},
		at: map[string][2]int32{"Toren": {3, 3}, "Bardo": {4, 3}, "Trova": {4, 4}, "Pensantus": {10, 3}, "Brisa": {4, 9}},
	})
	return &twoBards{a: a, e: a.passTo(t, e, "Pensantus"), roller: "Pensantus", others: a.spellReaders()}
}

// --- the lines ---

// Pipo's attack, held for two bards: the d20 10 is 15, 15 → 10 → 7 (a miss) with no question; the 1
// rolled again to 15 is 20, 20 → 15 → 12 (a hit against 12); the d8 die of 4 makes 19 → 14 → 11 (a miss).
func TestBothCutLinesAreCompletedByTheOneRoll(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		die     bool
		d20     int32
		answer  func(*playv1.AnswerHeldRollRequest)
		queued  []int
		total   int
		outcome string
	}{
		{name: "no question", d20: 10, total: 15, outcome: "errou"},
		{name: "Lucky", d20: 1, answer: luckyAnswer(15), total: 20, outcome: "acertou"},
		{name: "a Bardic die", die: true, d20: 10, answer: dieAnswer(true), queued: []int{4}, total: 19, outcome: "errou"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tb := enemyBards(t)
			if tc.die {
				tb.a.giveCombatantDie(t, "Pipo", tb.e)
			}
			tb.a.mustAttack(t, tb.a.caio, tb.e, "Pipo", battleaxe, "Bardo", d20(tc.d20))
			first := bardCut{bard: tb.cut(t, tb.a.master, cutWith(5)), die: 5, before: tc.total, after: tc.total - 5}
			tb.wantWaiting(t, first)
			second := bardCut{bard: tb.cut(t, tb.a.master, cutWith(3)), die: 3, before: tc.total - 5, after: tc.total - 8}
			if tc.answer != nil {
				tb.wantWaiting(t, first, second)
				offers := tb.a.listHeldRolls(t, tb.a.caio)
				if len(offers) != 1 {
					t.Fatalf("Pipo's questions = %v, want one", offers)
				}
				tb.a.h.roller.queue(tc.queued...)
				if _, err := tb.a.answerHeldRoll(t, tb.a.caio, offers[0].GetHoldId(), tc.answer); err != nil {
					t.Fatalf("AnswerHeldRoll() error = %v", err)
				}
			}
			tb.wantDone(t, tc.outcome, first, second)
		})
	}
}

// A spell attack cut twice: the d20 15 is 21, 21 → 16 → 13, a hit against 12.
func TestBothCutLinesOfASpellAttackAreCompleted(t *testing.T) {
	t.Parallel()
	tb := enemyBardsAgainstASpell(t, acidArrow)
	if _, err := tb.a.castKey(t, tb.a.ana, tb.e, "Pensantus", acidArrow, slotOfLevel(2), tb.a.at(t, "Bardo"), d20Face(15), newKey()); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	first := bardCut{bard: tb.cut(t, tb.a.master, cutWith(5)), die: 5, before: 21, after: 16}
	tb.wantWaiting(t, first)
	second := bardCut{bard: tb.cut(t, tb.a.master, cutWith(3)), die: 3, before: 16, after: 13}
	tb.wantDone(t, "acertou", first, second)
}

// The first bard cuts and the second lets it pass: the first line is completed by the roll, whether or not the roller is asked.
func TestTheFirstCutLineIsCompletedWhenTheSecondBardPasses(t *testing.T) {
	t.Parallel()
	for _, die := range []bool{false, true} {
		t.Run(map[bool]string{false: "no question", true: "a Bardic die"}[die], func(t *testing.T) {
			t.Parallel()
			tb := playerBards(t)
			if die {
				tb.a.giveCombatantDie(t, "Goblin", tb.e)
			}
			tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(8))
			first := bardCut{bard: tb.cut(t, tb.a.ana, typedAnswer(5)), die: 5, before: 12, after: 7}
			tb.wantWaiting(t, first)
			tb.cut(t, tb.a.bia, passAnswer)
			if die {
				tb.answerGoblin(t)
			}
			tb.wantDone(t, "errou", first)
		})
	}
}

// answerGoblin has the master keep the Goblin's die.
func (tb *twoBards) answerGoblin(t *testing.T) {
	t.Helper()
	offers := tb.a.listHeldRolls(t, tb.a.master)
	if len(offers) != 1 || offers[0].GetDie() == nil {
		t.Fatalf("the master's questions = %v, want the Goblin's die", offers)
	}
	if _, err := tb.a.answerHeldRoll(t, tb.a.master, offers[0].GetHoldId(), dieAnswer(false)); err != nil {
		t.Fatalf("AnswerHeldRoll() error = %v", err)
	}
}

// Both lines travel in the delta of the roll as a fresh read gives them, and the undo of the roll puts both back to waiting.
func TestBothCutLinesFollowTheDeltaAndTheUndoOfTheRoll(t *testing.T) {
	t.Parallel()
	tb := playerBards(t)
	tb.a.giveCombatantDie(t, "Goblin", tb.e)
	first, second := goblinTwice(t, tb)
	tb.wantWaiting(t, first, second)
	users := map[string]*user{"the master": tb.a.master}
	for who, u := range tb.others {
		users[who] = u
	}
	seen := map[string]int64{}
	for who, u := range users {
		seen[who] = tb.a.log(t, u, tb.e).GetLastSeq()
	}
	tb.answerGoblin(t)
	tb.wantDone(t, "errou", first, second)
	for who, u := range users {
		delta := tb.a.since(t, u, tb.e, seen[who])
		got, want := reactionTexts(delta), tb.a.cutLinesOf(t, u, tb.e)
		slices.Sort(got)
		slices.Sort(want)
		if delta.GetFull() || !slices.Equal(got, want) {
			t.Errorf("%s reads %q in the delta (full = %v), want the two lines of a fresh read %q", who, got, delta.GetFull(), want)
		}
	}
	tb.a.undoLast(t, tb.e)
	tb.wantWaiting(t, first, second)
}

// reactionTexts are the Cutting Words lines of a log response.
func reactionTexts(res *playv1.ListCombatLogResponse) []string {
	var out []string
	for _, r := range res.GetRounds() {
		for _, l := range r.GetEntries() {
			if l.GetKind() == playv1.CombatLogKind_COMBAT_LOG_KIND_REACTION_WINDOW {
				out = append(out, l.GetReactionTextPt())
			}
		}
	}
	return out
}

// A damage roll cut by two bards: each line reads the damage before and after its own die, in the order they answered. The Goblin's
// typed 6 and +2 is 8, then 8 → 6 (a die of 2) and 6 → 5 (a die of 1).
func TestBothCutLinesOfADamageRollReadTheirOwnNumbers(t *testing.T) {
	t.Parallel()
	tb := playerBards(t)
	tb.a.mustAttack(t, tb.a.master, tb.e, "Goblin", sword, "Toren", d20(19))
	tb.cut(t, tb.a.ana, passAnswer)
	tb.cut(t, tb.a.bia, passAnswer)
	pending := tb.a.firstPending(t)
	tb.a.mustDamage(t, tb.a.master, tb.e, pending, typedDamage(6))
	first := tb.cut(t, tb.a.ana, typedAnswer(2))
	second := tb.cut(t, tb.a.bia, typedAnswer(1))
	if status, amount := tb.a.pendingOf(t, pending); status != "rolled" || amount != 5 {
		t.Fatalf("the pending damage = %s for %d, want rolled for 5", status, amount)
	}
	for bard, numbers := range map[string]string{first: "d6 (2) subtraído da jogada de dano de Goblin: 8 → 6.", second: "d6 (1) subtraído da jogada de dano de Goblin: 6 → 5."} {
		tb.wantLine(t, "the master", tb.a.master, bard, bard+cutWords+numbers)
		for who, u := range tb.others {
			tb.wantLine(t, who, u, bard, bard+cutWords+"o dano de Goblin diminuiu.")
		}
	}
}

// A player who does not see the roller reads both lines as they were while it waited, with no name of the outcome or number, while the
// master reads both completed.
func TestBothCutLinesOfAHiddenRollerStayNeutralForThePlayers(t *testing.T) {
	t.Parallel()
	tb := playerBards(t)
	tb.a.giveCombatantDie(t, "Goblin", tb.e)
	first, second := goblinTwice(t, tb)
	setHidden(t, tb.a, tb.e, "Goblin", true)
	tb.answerGoblin(t)
	for _, c := range []bardCut{first, second} {
		tb.wantLine(t, "the master", tb.a.master, c.bard, c.done("Goblin", "errou"))
		for who, u := range tb.others {
			tb.wantLine(t, who, u, c.bard, c.bard+cutWords+"o ataque diminuiu.")
		}
	}
}
