package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A roll that waits keeps the distance it was taken at (RN-25, RN-31): the answer rolls from there,
// whatever was marked or unmarked meanwhile.

// heldShooter is a combat without a map with a halfling archer, Pipo, on turn and the Goblin.
func heldShooter(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	abilities := &rulesv1.AbilityScores{Strength: 14, Dexterity: 16, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 10}
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Pipo", "class:fighter", "race:halfling", 2, abilities, []string{longbowKey}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2, abilities, []string{battleaxe}, nil)
		a.bri = a.bia.hero(t, a.campaignID, "Orla", "class:fighter", "race:human", 2, abilities, []string{battleaxe}, nil)
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Pipo": 20, "Toren": 10, "Orla": 1}, reveal: []string{"Goblin"}, theatre: true,
	})
	return a, e
}

// unmarkBeside takes every pair of the combatant off, as the master.
func (a *armed) unmarkBeside(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	a.mustBeside(t, e, label)
}

// heldDistance is what is said and marked before a roll is held, and what is marked while it waits.
type heldDistance struct {
	said                 playv1.AttackDistance
	markedBefore, marked bool
	pairAfter            bool
}

func TestDistance_AHeldRollKeepsTheDistanceItWasTakenAt(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]heldDistance{
		"nothing said, then marked":   {marked: true, pairAfter: true},
		"in reach said, then marked":  {said: farInReach, marked: true, pairAfter: true},
		"beside said, then unmarked":  {said: farBeside, markedBefore: true, pairAfter: true},
		"nothing said beside, undone": {markedBefore: true, pairAfter: true},
	} {
		for answer, edit := range map[string]func(*playv1.AnswerLuckyRequest){"reroll": rerollInApp, "keep": keepTheOne} {
			t.Run(name+", "+answer, func(t *testing.T) {
				t.Parallel()
				heldRollKeepsItsDistance(t, tc, edit)
			})
		}
	}
}

// heldRollKeepsItsDistance holds a shot for Lucky, changes the marks, answers, and checks the roll.
func heldRollKeepsItsDistance(t *testing.T, tc heldDistance, edit func(*playv1.AnswerLuckyRequest)) {
	t.Helper()
	a, e := heldShooter(t)
	if tc.markedBefore {
		a.mustBeside(t, e, "Goblin", "Pipo")
	}
	// From beside the bow has disadvantage: two d20, the first a 1.
	a.h.roller.queue(1, 1)
	held := a.mustAttack(t, a.caio, e, "Pipo", longbowKey, "Goblin", far(tc.said, inAppRoll))
	if held.GetHeldRollOffer() == nil {
		t.Fatalf("RollAttack() = %v, want the Lucky question", held)
	}
	if tc.marked {
		a.mustBeside(t, e, "Goblin", "Pipo")
	} else {
		a.unmarkBeside(t, e, "Goblin")
	}
	a.h.roller.queue(12)
	res, err := a.answerLucky(t, a.caio, e, held.GetHeldRollOffer().GetHoldId(), edit)
	if err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	roll := res.GetAttack().GetRoll()
	if got := slices.ContainsFunc(roll.GetSources(), func(s *playv1.AdvantageSource) bool {
		return s.GetKind() == playv1.AdvantageSourceKind_ADVANTAGE_SOURCE_KIND_HOSTILE_NEARBY
	}); got != tc.markedBefore {
		t.Errorf("the roll's hostile nearby source = %v, want %v: the distance it was held with", got, tc.markedBefore)
	}
	want := []string{}
	if tc.pairAfter {
		want = []string{"Goblin"}
	}
	a.wantBeside(t, "after the answer", map[string][]string{"Pipo": want})
}

// The retry of a held roll is the same request with the distance it was sent with, and no caller can send
// what the hold keeps.
func TestDistance_TheRetryOfAHeldRollAndTheNumbersNoCallerSends(t *testing.T) {
	t.Parallel()
	a, e := heldShooter(t)
	key := newKey()
	sent := func(d playv1.AttackDistance, k string) (*playv1.RollAttackResponse, error) {
		return a.attack(t, a.caio, e, "Pipo", longbowKey, "Goblin", far(d, func(r *playv1.RollAttackRequest) {
			inAppRoll(r)
			r.IdempotencyKey = k
		}))
	}
	for _, d := range []playv1.AttackDistance{-2, -10, 99} {
		_, err := sent(d, newKey())
		wantCode(t, "RollAttack with a number that is no distance", err, connect.CodeInvalidArgument)
	}
	a.h.roller.queue(1)
	held, err := sent(farUnsaid, key)
	if err != nil || held.GetHeldRollOffer() == nil {
		t.Fatalf("RollAttack() = %v, %v; want the Lucky question", held, err)
	}
	a.h.roller.queue(12)
	if _, err := a.answerLucky(t, a.caio, e, held.GetHeldRollOffer().GetHoldId(), rerollInApp); err != nil {
		t.Fatalf("AnswerLucky() error = %v", err)
	}
	if _, err := sent(farUnsaid, key); err != nil {
		t.Errorf("the retry of the held roll error = %v, want the first answer", err)
	}
	_, err = sent(farInReach, key)
	wantCode(t, "the same key with another distance", err, connect.CodeInvalidArgument)
}

// A roll a reaction window holds is replayed from the distance it was taken at too.
func TestDistance_AWindowsReplayKeepsTheDistance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		caster, spell string
	}{
		"a weapon attack": {},
		"a spell attack":  {caster: "Brisa", spell: guidingBolt},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := distanceFight(t)
			a.setRules(t, enemyReactionsAlways)
			who := "Toren"
			if tc.caster != "" {
				who = tc.caster
				a.passTo(t, e, who)
			}
			a.mustBeside(t, e, "Goblin", who)
			a.h.roller.queue(15, 15)
			if tc.spell == "" {
				a.mustAttack(t, a.caio, e, who, longbowKey, "Goblin", far(farBeside, inAppRoll))
			} else {
				a.mustCast(t, a.bia, e, who, tc.spell, slotOfLevel(1), []*playv1.SpellTarget{{CombatantId: a.id(t, "Goblin"), Distance: farBeside}}, castInApp)
			}
			w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_MASTER_CHECK)
			if w == nil {
				t.Fatal("the master has no check")
			}
			a.unmarkBeside(t, e, "Goblin")
			a.h.roller.queue(15, 15)
			a.mustAnswer(t, a.master, e, w.GetId(), passAnswer)
			a.wantBeside(t, "after the replay", map[string][]string{who: {"Goblin"}})
		})
	}
}
