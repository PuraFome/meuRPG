package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A window passed while the roll made to answer it waits for a question takes that question with it: the roll never happens.

// throwBackAsks has the monk, who holds a Bardic die, throw the caught arrow back with the Inspiration spent, so that the roll waits
// for the die. The enemy next to the monk gives disadvantage and the Inspiration advantage, so it is one d20. It returns the hold.
func throwBackAsks(t *testing.T, c *caughtArrow, f *favorFight) string {
	t.Helper()
	c.giveCombatantDie(t, "Reator", c.e)
	f.give(t, c.pens)
	c.h.roller.queue(15)
	res, err := c.throwBack(t, c.ana, c.e, c.windowID, "Reator", "Goblin", func(r *playv1.RollAttackRequest) {
		r.Roll, r.SpendFavor = &playv1.RollAttackRequest_RollInApp{RollInApp: true}, true
	})
	if err != nil || res.GetHeldRollOffer().GetDie() == nil {
		t.Fatalf("RollAttack(throw back) = %v, %v; want the die's question", res, err)
	}
	if f.favorHolds(t) {
		t.Fatal("the throw back did not spend the Inspiration")
	}
	return res.GetHeldRollOffer().GetHoldId()
}

// wantAnswered says the window was answered.
func (c *caughtArrow) wantAnswered(t *testing.T) {
	t.Helper()
	var status string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT status FROM reaction_windows WHERE id = $1`, c.windowID).Scan(&status); err != nil {
		t.Fatalf("read the window: %v", err)
	}
	if status != windowAnswered {
		t.Errorf("the window is %q, want %q", status, windowAnswered)
	}
}

// wantNextRollAccepted has the monk's player answer a group check in the same round: the monk still holds the die, so the check asks
// about it anew and no question of an earlier roll refuses it.
func (c *caughtArrow) wantNextRollAccepted(t *testing.T) {
	t.Helper()
	check := c.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{c.pens.GetId()} })
	res, err := c.rollGroupWith(t, c.ana, check.GetId(), rollIn())
	if err != nil || res.GetHeldRollOffer().GetDie() == nil {
		t.Errorf("the monk's next roll = %v, %v; want it accepted, with the die's question", res, err)
	}
}

func TestKeepingTheArrowForgetsTheQuestionOfTheThrowBack(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		who  func(c *caughtArrow) *user
	}{
		{"the player keeps the arrow", func(c *caughtArrow) *user { return c.ana }},
		{"the master keeps the arrow", func(c *caughtArrow) *user { return c.master }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCaughtArrow(t)
			f := favorFightOf(t, c.armed, c.e)
			id := throwBackAsks(t, c, f)
			c.mustAnswer(t, tc.who(c), c.e, c.windowID, passAnswer)
			wantQuestionOver(t, f.favorParty, id, true)
			nobodyHasQuestions(t, c.armed)
			c.wantAnswered(t)
			if got, want := c.state(t), (arrowState{status: "rolled", reactionUsed: true}); got != want {
				t.Errorf("the state = %+v, want the arrow kept (%+v)", got, want)
			}
			c.wantNextRollAccepted(t)
		})
	}
}
