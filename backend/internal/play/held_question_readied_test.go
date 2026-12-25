package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The use of a readied attack or spell whose roll waits for a question (RN-31; SRD 5.1, "Ready"): when the creature it was made at
// falls or leaves the combat the use cannot happen, so the question ends, the Inspiration it spent comes back once, and the READIED
// window takes "Usar" or "Deixar passar" again. A creature that is only hidden may be shown again, so its question stays.

// wantEndedOnce says the question is gone, listed for nobody, and the Inspiration it spent (when it did) is the one row again.
func wantEndedOnce(t *testing.T, party *favorParty, holdID string, spent bool) {
	t.Helper()
	wantQuestionOver(t, party, holdID, spent)
	nobodyHasQuestions(t, party.armed)
}

// wantMasterPassesTheTurn has the master alone end the turn and checks it moved on.
func wantMasterPassesTheTurn(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	before := a.get(t, a.master).GetCurrentCombatantId()
	if _, err := a.endTurn(t, a.master, e, true); err != nil {
		t.Errorf("the master's EndTurn() error = %v", err)
		return
	}
	if got := a.get(t, a.master).GetCurrentCombatantId(); got == before {
		t.Errorf("the turn did not move on from %s", before)
	}
}

// readiedCaster is a halfling who readies on their turn and releases once the master fires: release makes the roll with the
// Inspiration, which gives two d20s.
type readiedCaster struct {
	name, label string
	ready       func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.ReadyActionRequest
	release     func(t *testing.T, a *armed, e *playv1.Encounter, windowID string) (holdID string, err error)
}

// player is the user who plays the caster.
func (c readiedCaster) player(a *armed) *user {
	return map[string]*user{"Toren": a.caio, "Pensantus": a.ana, "Brisa": a.bia}[c.label]
}

// characterID is the caster's character.
func (c readiedCaster) characterID(a *armed) string {
	return map[string]string{"Toren": a.toren.GetId(), "Pensantus": a.pens.GetId(), "Brisa": a.bri.GetId()}[c.label]
}

// releaseByAttack is RollAttack on the Goblin through the READIED window: a readied weapon attack or spell attack cantrip.
func releaseByAttack(label, key string) func(*testing.T, *armed, *playv1.Encounter, string) (string, error) {
	return func(t *testing.T, a *armed, e *playv1.Encounter, windowID string) (string, error) {
		t.Helper()
		u := readiedCaster{label: label}.player(a)
		res, err := a.attack(t, u, e, label, key, "Goblin", func(r *playv1.RollAttackRequest) {
			inAppRoll(r)
			r.SpendFavor, r.CatchWindowId = true, windowID
		})
		return res.GetHeldRollOffer().GetHoldId(), err
	}
}

var (
	readiedAxe = readiedCaster{
		name: "a weapon attack", label: "Toren",
		ready: func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.ReadyActionRequest {
			t.Helper()
			return a.readyAttack(t, e)
		},
		release: releaseByAttack("Toren", battleaxe),
	}
	readiedCantrip = readiedCaster{
		name: "a spell attack cantrip", label: "Pensantus",
		ready: func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.ReadyActionRequest {
			t.Helper()
			return a.readySpell(t, e, "Pensantus", fireBolt, 0, "Goblin")
		},
		release: releaseByAttack("Pensantus", fireBolt),
	}
	readiedBolt = readiedCaster{
		name: "a spell attack with a slot", label: "Brisa",
		ready: func(t *testing.T, a *armed, e *playv1.Encounter) *playv1.ReadyActionRequest {
			t.Helper()
			return a.readySpell(t, e, "Brisa", guidingBolt, 1, "Goblin")
		},
		release: func(t *testing.T, a *armed, e *playv1.Encounter, _ string) (string, error) {
			t.Helper()
			res, err := a.cast(t, a.bia, e, "Brisa", guidingBolt, nil, a.at(t, "Goblin"), func(r *playv1.CastSpellRequest) {
				r.Roll, r.SpendFavor = &playv1.CastSpellRequest_RollInApp{RollInApp: true}, true
			})
			return res.GetHeldRollOffer().GetHoldId(), err
		},
	}
)

// readiedAsk is a readied use waiting for its Lucky question, with the Inspiration spent.
type readiedAsk struct {
	*armed
	e                *playv1.Encounter
	party            *favorParty
	caster           readiedCaster
	windowID, holdID string
}

// askReadied readies, fires and releases with two 1s. before runs just before the release.
func askReadied(t *testing.T, c readiedCaster, before ...func(a *armed)) *readiedAsk {
	t.Helper()
	a := newCastersOf(t, 3, "race:halfling")
	e := a.castersFight(t, 1)
	// Away from every caster, so no spell attack is made next to an enemy.
	a.execSQL(t, `UPDATE combatants SET grid_col = 3, grid_row = 3 WHERE label = 'Capitão Goblin'`)
	e = a.passTo(t, e, c.label)
	a.mustReady(t, c.player(a), c.ready(t, a, e))
	e = a.mustEndTurn(t, a.master, e)
	w := a.mustFire(t, e, c.label)
	party := favorPartyOf(t, a)
	if err := party.grant(c.characterID(a)); err != nil {
		t.Fatalf("GrantFavor() error = %v", err)
	}
	for _, do := range before {
		do(a)
	}
	a.h.roller.queue(1, 1)
	holdID, err := c.release(t, a, e, w.GetId())
	if err != nil || holdID == "" || party.rows(t) != 0 {
		t.Fatalf("the release = hold %q, %v (Inspiration rows %d); want the Lucky question with the Inspiration spent", holdID, err, party.rows(t))
	}
	return &readiedAsk{armed: a, e: e, party: party, caster: c, windowID: w.GetId(), holdID: holdID}
}

// targetLoss takes the Goblin, the creature named at Ready, out of the fight.
type targetLoss struct {
	name string
	lose func(t *testing.T, q *readiedAsk)
}

var targetLosses = []targetLoss{
	{"the target falls", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		if _, err := q.adjustHP(t, q.e, "Goblin", damageHP(100)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints(Goblin) error = %v", err)
		}
	}},
	{"the target is removed", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		if _, err := q.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
			CampaignId: q.campaignID, EncounterId: q.e.GetId(), CombatantId: q.id(t, "Goblin"), IdempotencyKey: newKey(),
		})); err != nil {
			t.Fatalf("RemoveCombatant(Goblin) error = %v", err)
		}
	}},
}

// windowWay answers, as the master alone, the window whose question ended.
type windowWay struct {
	name string
	do   func(t *testing.T, q *readiedAsk)
}

var windowWays = []windowWay{
	{"the window is let pass", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.mustAnswer(t, q.master, q.e, q.windowID, passAnswer)
		if got := q.readiedStatus(t, q.caster.label); got != readiedIgnored {
			t.Errorf("rows after the pass = %q, want ignored", got)
		}
	}},
	{"the window is used on another creature", func(t *testing.T, q *readiedAsk) {
		t.Helper()
		q.execSQL(t, `UPDATE combatants SET grid_col = 6, grid_row = 4 WHERE label = 'Capitão Goblin'`)
		q.h.roller.queue(2, 2) // misses, whether the roll takes one die or two
		res := q.mustAnswer(t, q.master, q.e, q.windowID, func(r *playv1.AnswerReactionRequest) {
			useAnswer(0)(r)
			r.CreatureIds = []string{q.id(t, "Capitão Goblin")}
		})
		if !res.GetResult().GetUsed() || q.readiedStatus(t, q.caster.label) != readiedFired {
			t.Errorf("the use = %v, rows %q; want it used and fired", res.GetResult(), q.readiedStatus(t, q.caster.label))
		}
	}},
}

func TestAReadiedQuestionEndsWhenItsTargetFallsOrLeavesAndTheWindowIsAnsweredAgain(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		for _, loss := range targetLosses {
			for _, way := range windowWays {
				t.Run(c.name+", "+loss.name+", "+way.name, func(t *testing.T) {
					t.Parallel()
					q := askReadied(t, c)
					loss.lose(t, q)
					wantEndedOnce(t, q.party, q.holdID, true)
					if !q.readiedOpen(t, c.label) {
						t.Fatal("the READIED window closed with the question")
					}
					way.do(t, q)
					wantEndedOnce(t, q.party, q.holdID, true)
					wantMasterPassesTheTurn(t, q.armed, q.e)
				})
			}
		}
	}
}

// setGoblinHidden hides or shows the Goblin.
func (a *armed) setGoblinHidden(t *testing.T, e *playv1.Encounter, hidden bool) {
	t.Helper()
	if _, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: hidden,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(Goblin, %v) error = %v", hidden, err)
	}
}

// The road of the master alone while the target is hidden: show it and answer the question after the player's first seconds.
func TestAReadiedQuestionStaysWhileItsTargetIsHiddenAndTheMasterShowsItAndAnswers(t *testing.T) {
	t.Parallel()
	for _, c := range []readiedCaster{readiedAxe, readiedCantrip, readiedBolt} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			q := askReadied(t, c)
			q.setGoblinHidden(t, q.e, true)
			if !q.party.holdExists(t, q.holdID) || q.party.rows(t) != 0 || !q.readiedOpen(t, c.label) {
				t.Fatalf("after hiding the target: hold there %v, Inspiration rows %d; want the question kept as it was", q.party.holdExists(t, q.holdID), q.party.rows(t))
			}
			q.setGoblinHidden(t, q.e, false)
			q.h.afterThePlayersChance()
			if _, err := q.answerHeldRoll(t, q.master, q.holdID, luckyAnswer(2)); err != nil {
				t.Fatalf("the master's answer error = %v", err)
			}
			if got := q.readiedStatus(t, c.label); got != readiedFired {
				t.Errorf("rows after the answer = %q, want fired", got)
			}
			nobodyHasQuestions(t, q.armed)
			wantMasterPassesTheTurn(t, q.armed, q.e)
		})
	}
}
