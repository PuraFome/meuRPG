package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Whatever ends what a question waits for ends the question, with the Inspiration it spent back once (RN-31): the target of a contest
// its initiator is asked about, a death saving throw of a character that is healed, and a combat that ends over a creature's roll.

// contestLoss takes the target of the contest, the Hobgoblin, out of the fight.
type contestLoss struct {
	name string
	lose func(t *testing.T, c *cx)
}

var contestLosses = []contestLoss{
	{"the target falls", func(t *testing.T, c *cx) {
		t.Helper()
		if _, err := c.adjustHP(t, c.e, c.hob, damageHP(100)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", c.hob, err)
		}
	}},
	{"the target is removed", func(t *testing.T, c *cx) {
		t.Helper()
		if _, err := c.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, c.hob), IdempotencyKey: newKey(),
		})); err != nil {
			t.Fatalf("RemoveCombatant(%s) error = %v", c.hob, err)
		}
	}},
}

// askContest has the halfling Toren start the contest on the Hobgoblin with the Inspiration, and returns the question that waits with
// it spent. The Goblin stands next to him too.
func askContest(t *testing.T, purpose playv1.ContestPurpose, k askRoll) (*cx, *favorParty, string) {
	t.Helper()
	a := newCastersOf(t, 3, "race:halfling")
	c := a.arena(t, arenaPlan{at: map[string][2]int32{"Goblin": {2, 3}}})
	party := favorPartyOf(t, a)
	if k.die {
		a.giveCombatantDie(t, "Toren", c.e)
	}
	if err := party.grant(a.toren.GetId()); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	c.h.roller.queue(k.d20s...)
	res, err := c.startContest(t, a.caio, func(r *playv1.StartContestRequest) {
		r.InitiatorId, r.TargetId, r.Purpose, r.SpendFavor = c.id(t, "Toren"), c.id(t, c.hob), purpose, true
	})
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" || party.rows(t) != 0 {
		t.Fatalf("StartContest() = %v, %v; want the question with the Inspiration spent", res, err)
	}
	return c, party, id
}

// wantContestsAnother has Toren start a contest on the Goblin in the same turn; a die he still holds is asked about, and kept.
func wantContestsAnother(t *testing.T, c *cx, ended string) {
	t.Helper()
	res, err := c.grapple(t, c.caio, "Toren", "Goblin", 10)
	if err != nil {
		t.Errorf("Toren's grapple on the Goblin error = %v, want it accepted: the first contest was not made", err)
		return
	}
	id := res.GetHeldRollOffer().GetHoldId()
	if id == ended {
		t.Errorf("the grapple on the Goblin answers with the question %s that ended", id)
	}
	if id != "" {
		if _, err := c.answerHeldRoll(t, c.caio, id, dieAnswer(false)); err != nil {
			t.Errorf("the answer of the second contest error = %v", err)
		}
	}
}

func TestAContestQuestionOfItsInitiatorEndsWhenTheTargetFallsOrLeaves(t *testing.T) {
	t.Parallel()
	purposes := []struct {
		name    string
		purpose playv1.ContestPurpose
	}{
		{"grapple", playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE},
		{"shove", playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE},
	}
	for _, p := range purposes {
		for _, k := range askRolls {
			for _, loss := range contestLosses {
				t.Run(p.name+", "+k.name+", "+loss.name, func(t *testing.T) {
					t.Parallel()
					c, party, id := askContest(t, p.purpose, k)
					loss.lose(t, c)
					wantEndedOnce(t, party, id, true)
					wantContestsAnother(t, c, id)
				})
			}
		}
	}
}

// healing brings Toren back above 0 hit points while his death save waits.
type healing struct {
	name string
	heal func(t *testing.T, a *armed, e *playv1.Encounter)
}

var healings = []healing{
	{"a readied Cure Wounds of another", func(t *testing.T, a *armed, e *playv1.Encounter) {
		t.Helper()
		w := a.mustFire(t, e, "Brisa")
		a.mustAnswer(t, a.bia, e, w.GetId(), withTargets(a.at(t, "Toren")...))
		a.h.roller.queue(4)
		a.mustDamage(t, a.bia, e, a.firstPending(t), inAppDamage) // the heal lands when its die is rolled
	}},
	{"the master's correction", func(t *testing.T, a *armed, _ *playv1.Encounter) {
		t.Helper()
		a.correct(t, a.toren, hpIs(5))
	}},
}

// askedDeathSave is the halfling Toren's turn at 0 hit points with the Lucky question of his death save open, next to the Goblin,
// with Brisa beside him holding a readied Cure Wounds.
func askedDeathSave(t *testing.T) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newCastersOf(t, 3, "race:halfling")
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{3},
		players: map[string]int32{"Brisa": 18, "Toren": 10, "Pensantus": 5},
		reveal:  []string{"Goblin"},
		at:      map[string][2]int32{"Toren": {3, 3}, "Brisa": {3, 4}, "Goblin": {4, 3}, "Pensantus": {10, 3}},
	})
	a.mustReady(t, a.bia, a.readySpell(t, e, "Brisa", cureWounds, 1, "Toren"))
	a.correct(t, a.toren, hpIs(0))
	e = a.mustEndTurn(t, a.bia, e)
	res, err := a.deathSave(t, a.caio, e, "Toren", deathFace(1))
	id := res.GetHeldRollOffer().GetHoldId()
	if err != nil || id == "" {
		t.Fatalf("RollDeathSave() = %v, %v; want Lucky's question", res, err)
	}
	return a, e, id
}

// A death save takes no Inspiration, so the question has none to give back.
func TestADeathSaveQuestionEndsWhenTheCharacterIsHealedAndTheNextRollIsAccepted(t *testing.T) {
	t.Parallel()
	for _, h := range healings {
		t.Run(h.name, func(t *testing.T) {
			t.Parallel()
			a, e, id := askedDeathSave(t)
			h.heal(t, a, e)
			wantEndedOnce(t, favorPartyOf(t, a), id, false)
			if _, err := a.attack(t, a.caio, e, "Toren", battleaxe, "Goblin", proneD20s); err != nil {
				t.Errorf("Toren's attack on the same turn error = %v, want it accepted", err)
			}
		})
	}
}

// openHolds counts the questions with no answer that match the column of inspiration_holds.
func openHolds(t *testing.T, a *armed, column, id string) int {
	t.Helper()
	var n int
	sql := `SELECT count(*) FROM inspiration_holds WHERE answer_key IS NULL AND ` + column + ` = $1`
	if err := a.h.pool.QueryRow(t.Context(), sql, id).Scan(&n); err != nil {
		t.Fatalf("count the open holds: %v", err)
	}
	return n
}

func TestTheEndOfTheCombatEndsTheQuestionOfACreature(t *testing.T) {
	t.Parallel()
	a, e := wolfFight(t)
	a.giveCombatantDie(t, "Lobo atroz 1", e)
	a.h.roller.queue(2)
	res, err := a.attack(t, a.bia, e, "Lobo atroz 1", direWolfBite, "Goblin", inAppRoll)
	if err != nil || res.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("the wolf's attack = %v, %v; want the die's question", res, err)
	}
	a.endCombat(t, e)
	if n := openHolds(t, a, "encounter_id", e.GetId()); n != 0 {
		t.Errorf("%d questions of the combat are open after it ended, want none", n)
	}
}
