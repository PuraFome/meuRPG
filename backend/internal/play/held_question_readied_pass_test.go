package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// "Deixar passar" on a readied use whose question can no longer be answered (RN-10): the creature it was made at is one the
// roller is not shown. The master alone passes it; the question ends and what its roll spent comes back once.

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

// window is the READIED window as the master reads it.
func (q *readiedAsk) window(t *testing.T) *playv1.ReactionWindow {
	t.Helper()
	list := q.get(t, q.master).GetReactionWindows()
	i := slices.IndexFunc(list, func(w *playv1.ReactionWindow) bool { return w.GetId() == q.windowID })
	if i < 0 {
		t.Fatalf("the master reads no window %s", q.windowID)
	}
	return list[i]
}

// wantPassPending has u try to pass and checks it is refused as any action while a reaction waits.
func (q *readiedAsk) wantPassPending(t *testing.T, u *user) refusal {
	t.Helper()
	_, err := q.answerReaction(t, u, q.e, q.windowID, passAnswer)
	wantBlockedBy(t, "AnswerReaction(PASS)", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_REACTION_PENDING)
	if err == nil {
		t.FailNow()
	}
	mustStillWait(t, q.party, q.holdID, "a refused pass")
	return refusalOf(t, err)
}

// masterAnswerRefused checks that the answer of the question is refused and the question stays.
func (q *readiedAsk) masterAnswerRefused(t *testing.T) {
	t.Helper()
	q.h.afterThePlayersChance()
	_, err := q.answerHeldRoll(t, q.master, q.holdID, luckyAnswer(2))
	wantCode(t, "the answer for a target that is not shown", err, connect.CodeNotFound)
	mustStillWait(t, q.party, q.holdID, "a refused answer")
}

func TestTheMasterPassesAReadiedUseWhoseTargetIsNotShown(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		for _, way := range unseenWays {
			t.Run(c.name+", "+way.name, func(t *testing.T) {
				t.Parallel()
				wantOnlyTheMasterPasses(t, c, way)
			})
		}
	}
}

// wantOnlyTheMasterPasses plays one way of losing sight of the target: the player is refused, the master passes, the
// question ends once, the pass is not undone and the turn ends.
func wantOnlyTheMasterPasses(t *testing.T, c readiedCaster, way unseenWay) {
	t.Helper()
	q := askReadied(t, c)
	way.take(t, q)
	q.masterAnswerRefused(t)
	first := q.wantPassPending(t, c.player(q.armed))
	if second := q.wantPassPending(t, c.player(q.armed)); second != first {
		t.Errorf("the player's second refusal = %+v, want the first %+v", second, first)
	}
	if w := q.window(t); w.GetAnswerNow() || !w.GetPassOnly() {
		t.Errorf("the master's window: answer_now %v, pass_only %v; want only the pass", w.GetAnswerNow(), w.GetPassOnly())
	}
	q.mustAnswer(t, q.master, q.e, q.windowID, passAnswer)
	if got := q.readiedStatus(t, c.label); got != readiedIgnored {
		t.Errorf("rows after the pass = %q, want ignored", got)
	}
	wantEndedOnce(t, q.party, q.holdID, true)
	q.wantUndoRefused(t, q.e, newUndoWatch(t, q.armed))
	wantMasterPassesTheTurn(t, q.armed, q.e)
}

func TestTheMasterPassesAReadiedUseWhoseInspirationWasRefunded(t *testing.T) {
	t.Parallel()
	q := askReadied(t, readiedAxe)
	if _, err := q.master.favor.AnswerFavorRefund(t.Context(), connect.NewRequest(&playv1.AnswerFavorRefundRequest{
		CampaignId: q.campaignID, PromptId: q.party.onlyPromptID(t), GiveBack: true, IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("AnswerFavorRefund(Devolver) error = %v", err)
	}
	q.setGoblinHidden(t, q.e, true)
	q.mustAnswer(t, q.master, q.e, q.windowID, passAnswer)
	wantEndedOnce(t, q.party, q.holdID, true)
}

// A question that can still be answered keeps the pass waiting, for the master too: the target is shown, or only out of reach.
func TestTheMasterCannotPassAReadiedUseThatCanStillBeAnswered(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			q := askReadied(t, c)
			q.wantPassPending(t, q.master)
			q.setGoblinHidden(t, q.e, true)
			q.setGoblinHidden(t, q.e, false)
			q.put(t, "Goblin", 12, 8)
			q.wantPassPending(t, q.master)
			if w := q.window(t); w.GetAnswerNow() || w.GetPassOnly() {
				t.Errorf("the master's window: answer_now %v, pass_only %v; want neither", w.GetAnswerNow(), w.GetPassOnly())
			}
		})
	}
}
