package play

import (
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The answer to the question of a readied use that does not find its target ends the question (RN-10): the Inspiration comes back
// once and the window stays open, with nothing held.

// unseenWay takes the Goblin out of the roller's sight.
type unseenWay struct {
	name string
	take func(t *testing.T, q *readiedAsk)
}

var unseenWays = []unseenWay{
	{"the master hides it", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.setGoblinHidden(t, q.e, true)
	}},
	{"the master moves it behind walls", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.goblinBehindWalls(t)
	}},
}

// goblinBehindWalls turns the fog of the map on, lit, has the master move the Goblin away and walls it in.
func (q *readiedAsk) goblinBehindWalls(t *testing.T) {
	t.Helper()
	msvc, server := q.h.mapsService(t)
	f := &fogCave{cave: &cave{armed: q.armed}, msvc: msvc, server: server}
	q.execSQL(t, `UPDATE maps SET fog_enabled = true, base_light = 'bright'`)
	q.put(t, "Goblin", 12, 5)
	var walls []*mapsv1.MapSquare
	for col := int32(11); col <= 13; col++ {
		for row := int32(4); row <= 6; row++ {
			if col != 12 || row != 5 {
				walls = append(walls, &mapsv1.MapSquare{Col: col, Row: row})
			}
		}
	}
	f.paint(t, mapsv1.MapLayer_MAP_LAYER_WALL, 1, walls...)
	if f.seesSquare(t, q.caster.player(q.armed), 12, 5) {
		t.Fatal("the roller's player sees the Goblin's square: the walls hide nothing")
	}
}

// refusedForTheTarget has u answer the question and checks the refusal ended it, giving the Inspiration back once, and wrote nothing
// else: the window is open, the row and the reaction are as they were.
func (q *readiedAsk) refusedForTheTarget(t *testing.T, u *user) {
	t.Helper()
	events, status := q.events(t), q.readiedStatus(t, q.caster.label)
	_, err := q.answerHeldRoll(t, u, q.holdID, luckyAnswer(2))
	wantCode(t, "the answer for a target that is not shown", err, connect.CodeNotFound)
	wantEndedOnce(t, q.party, q.holdID, true)
	if got := q.events(t); got != events {
		t.Errorf("events after the refused answer = %d, want %d", got, events)
	}
	if got := q.readiedStatus(t, q.caster.label); got != status || !q.readiedOpen(t, q.caster.label) {
		t.Errorf("after the refused answer: rows %q (want %q), window open %v", got, status, q.readiedOpen(t, q.caster.label))
	}
	if q.reactionUsedBy(t, q.caster.label) {
		t.Error("the refused answer spent the reaction")
	}
}

// forEachUnseenTarget runs do for each kind of readied use and each way of losing sight of its target, with the question asked.
func forEachUnseenTarget(t *testing.T, do func(t *testing.T, q *readiedAsk)) {
	t.Helper()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		for _, way := range unseenWays {
			t.Run(c.name+", "+way.name, func(t *testing.T) {
				t.Parallel()
				q := askReadied(t, c)
				way.take(t, q)
				do(t, q)
			})
		}
	}
}

func TestAReadiedQuestionEndsWhenItsAnswerDoesNotFindTheTarget(t *testing.T) {
	t.Parallel()
	forEachUnseenTarget(t, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.refusedForTheTarget(t, q.caster.player(q.armed))
		q.mustAnswer(t, q.master, q.e, q.windowID, passAnswer)
		if got := q.readiedStatus(t, q.caster.label); got != readiedIgnored {
			t.Errorf("rows after the pass = %q, want ignored", got)
		}
		wantEndedOnce(t, q.party, q.holdID, true)
		wantMasterPassesTheTurn(t, q.armed, q.e)
	})
}

func TestAReadiedQuestionEndedForTheTargetLeavesTheUseToBeTriedAgain(t *testing.T) {
	t.Parallel()
	forEachUnseenTarget(t, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.refusedForTheTarget(t, q.caster.player(q.armed))
		windowWays[1].do(t, q)
		wantEndedOnce(t, q.party, q.holdID, true)
		wantMasterPassesTheTurn(t, q.armed, q.e)
	})
}

func TestThePassAfterAReadiedQuestionEndedForTheTargetIsUndone(t *testing.T) {
	t.Parallel()
	forEachUnseenTarget(t, func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.refusedForTheTarget(t, q.caster.player(q.armed))
		w := newUndoWatch(t, q.armed)
		before := w.picture(t)
		q.mustAnswer(t, q.master, q.e, q.windowID, passAnswer)
		q.mustUndo(t, q.e)
		if diff := difference(before, w.picture(t)); len(diff) != 0 {
			t.Errorf("the undo of the pass left the combat changed by %v", diff)
		}
		if !q.readiedOpen(t, q.caster.label) {
			t.Error("the undo of the pass did not open the window again")
		}
	})
}

// The master's answer ends the question too, also when he had given the Inspiration back; then the window is the player's own.
func TestTheMastersAnswerEndsAReadiedQuestionWhoseInspirationWasRefunded(t *testing.T) {
	t.Parallel()
	q := askReadied(t, readiedAxe)
	if _, err := q.master.favor.AnswerFavorRefund(t.Context(), connect.NewRequest(&playv1.AnswerFavorRefundRequest{
		CampaignId: q.campaignID, PromptId: q.party.onlyPromptID(t), GiveBack: true, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("AnswerFavorRefund(Devolver) error = %v", err)
	}
	q.setGoblinHidden(t, q.e, true)
	q.h.afterThePlayersChance()
	q.refusedForTheTarget(t, q.master)
	q.mustAnswer(t, readiedAxe.player(q.armed), q.e, q.windowID, passAnswer)
	wantMasterPassesTheTurn(t, q.armed, q.e)
}

// Hiding the target ends nothing by itself: while the question is open the window waits for it, for the master too.
func TestTheMasterCannotPassAReadiedUseWhileItsQuestionIsOpen(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			q := askReadied(t, c)
			q.setGoblinHidden(t, q.e, true)
			_, err := q.answerReaction(t, q.master, q.e, q.windowID, passAnswer)
			wantBlockedBy(t, "AnswerReaction(PASS)", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING)
			mustStillWait(t, q.party, q.holdID, "a refused pass")
		})
	}
}

// The throw back of Deflect Missiles is made through a window too: its question ends the same way, and the arrow may still be kept.
func TestTheQuestionOfAThrowBackEndsWhenItsAnswerDoesNotFindTheTarget(t *testing.T) {
	t.Parallel()
	c := newCaughtArrow(t)
	f := favorFightOf(t, c.armed, c.e)
	id := throwBackAsks(t, c, f)
	c.setGoblinHidden(t, c.e, true)
	_, err := c.answerHeldRoll(t, c.ana, id, dieAnswer(false))
	wantCode(t, "the answer for a target that is not shown", err, connect.CodeNotFound)
	wantQuestionOver(t, f.favorParty, id, true)
	nobodyHasQuestions(t, c.armed)
	c.mustAnswer(t, c.ana, c.e, c.windowID, passAnswer)
	c.wantAnswered(t)
}
