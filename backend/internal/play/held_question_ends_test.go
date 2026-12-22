package play

import (
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A held question ends with what it was asked for: a combat that starts, a turn that ends, a window answered another way, a puzzle
// that has no more hints to try. Whatever ends it, the roller's next roll is accepted and the
// Inspiration the question spent goes back, once.

// nobodyHasQuestions says no held question is listed for anyone at the table.
func nobodyHasQuestions(t *testing.T, a *armed) {
	t.Helper()
	for who, u := range map[string]*user{"master": a.master, "Caio": a.caio, "Ana": a.ana, "Bia": a.bia} {
		if got := a.listHeldRolls(t, u); len(got) != 0 {
			t.Errorf("%s still lists the held questions %v", who, got)
		}
	}
}

// --- a combat starts ---

// halflingSearch is a cave with a halfling Toren next to a hidden pit, out of any combat.
func halflingSearch(t *testing.T) *trapRig {
	t.Helper()
	cave := newCaveOf(t, 3, []string{burningHands}, func(a *armed) *charactersv1.Character {
		return a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:halfling", 2,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
	})
	r := newTrapRigOn(t, cave)
	r.trap(t, "Fosso Dourado", 9, 7, func(s *mapsv1.TrapSpec) { s.NoticeDc, s.FindDc = 0, 14 })
	r.place(t, r.toren.GetId(), 8, 7)
	return r
}

// askLuckyInASearch searches for the pit with a d20 of 1 (two of them with the Inspiration, which gives advantage), so the roll waits
// for the Lucky question. It returns the hold.
func askLuckyInASearch(t *testing.T, r *trapRig, spent bool) string {
	t.Helper()
	ones := []int{1}
	if spent {
		if err := favorPartyOf(t, r.armed).grant(r.toren.GetId()); err != nil {
			t.Fatalf("GrantFavor() error = %v", err)
		}
		ones = []int{1, 1}
	}
	r.h.roller.queue(ones...)
	res, err := r.caio.play.SearchForTraps(t.Context(), connect.NewRequest(&playv1.SearchForTrapsRequest{
		CampaignId: r.campaignID, IdempotencyKey: newKey(), Skill: investigation, SpendFavor: spent,
		Roll: &playv1.SearchForTrapsRequest_RollInApp{RollInApp: true},
	}))
	if err != nil || res.Msg.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("SearchForTraps() = %v, %v; want the Lucky question", res, err)
	}
	return res.Msg.GetHeldRollOffer().GetHoldId()
}

// The halfling's 1 of a trap search waits when the master sets up a combat: the initiative is a new roll of the character, so it is
// accepted and the combat begins.
func TestALuckyQuestionFromATrapSearchDoesNotRefuseTheInitiativeOfTheCombat(t *testing.T) {
	t.Parallel()
	for _, spent := range []bool{false, true} {
		t.Run(map[bool]string{false: "with no Inspiration", true: "with the Inspiration spent"}[spent], func(t *testing.T) {
			t.Parallel()
			r := halflingSearch(t)
			id := askLuckyInASearch(t, r, spent)
			e := r.start(t, plan{npcs: []*playv1.Participant{{CharacterId: r.capitao.GetId()}}, npcRolls: []int{2}, setup: true})
			res, err := r.submitInitiative(t, r.caio, e, "Toren", 12)
			if err != nil {
				t.Fatalf("SubmitInitiative(Toren) error = %v, want it accepted", err)
			}
			if res.GetHeldRollOffer() != nil {
				t.Fatalf("the initiative asks %v, want a plain roll (a 12, no die)", res.GetHeldRollOffer())
			}
			r.submitFaceKeepingTheD20(t, e, "Pensantus", 8)
			r.submitFaceKeepingTheD20(t, e, "Brisa", 9)
			if _, err := r.master.combat.BeginCombat(t.Context(), connect.NewRequest(&playv1.BeginCombatRequest{
				CampaignId: r.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("BeginCombat() error = %v", err)
			}
			wantQuestionOver(t, favorPartyOf(t, r.armed), id, spent)
			nobodyHasQuestions(t, r.armed)
		})
	}
}

// wantQuestionOver says the hold is gone and the Inspiration it spent is the character's one row again.
func wantQuestionOver(t *testing.T, f *favorParty, holdID string, spent bool) {
	t.Helper()
	if f.holdExists(t, holdID) {
		t.Errorf("the hold %s is still there", holdID)
	}
	if spent && f.rows(t) != 1 {
		t.Errorf("Inspiration rows = %d, want the one that was spent back", f.rows(t))
	}
}

// --- the turn ends ---

// turnQuestion is a question of a roll Toren makes on his own turn, with the Inspiration spent. Both rolls miss when answered, so no
// damage holds the turn afterwards.
type turnQuestion struct {
	name   string
	reason playv1.ResourceBlockedReason
	ask    func(t *testing.T, f *favorFight) string
	answer func(*playv1.AnswerHeldRollRequest)
}

var turnQuestions = []turnQuestion{
	// Two 1s with advantage; one is rolled again to a 2: the 2 plus Toren's +6 is 8 against AC 12.
	{
		"a Lucky 1", playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_LUCKY_PENDING,
		func(t *testing.T, f *favorFight) string { t.Helper(); return f.spentOnLucky(t) }, luckyAnswer(2),
	},
	// The higher of 2 and 3 plus 6 is 9 against AC 12; the die is kept.
	{
		"a Bardic die", playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_INSPIRATION_PENDING,
		func(t *testing.T, f *favorFight) string {
			t.Helper()
			f.giveCombatantDie(t, "Toren", f.e)
			f.give(t, f.toren)
			f.h.roller.queue(2, 3)
			held, err := favorPaths[0].send(t, f, f.caio, newKey(), true, nil)
			if err != nil || held.holdID == "" || f.favorHolds(t) {
				t.Fatalf("the attack with a die = %+v, %v; want the die's question with the Inspiration spent", held, err)
			}
			return held.holdID
		}, dieAnswer(false),
	},
}

// endTurnOfToren sends the EndTurn of Toren's turn as u under the key.
func (f *favorFight) endTurnOfToren(t *testing.T, u *user, key string) error {
	t.Helper()
	_, err := u.combat.EndTurn(t.Context(), connect.NewRequest(&playv1.EndTurnRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), IdempotencyKey: key, ExpectedCombatantId: f.id(t, "Toren"),
	}))
	return err
}

func (f *favorFight) wantTurnOf(t *testing.T, label string) {
	t.Helper()
	if got, want := f.get(t, f.master).GetCurrentCombatantId(), f.id(t, label); got != want {
		t.Errorf("the turn is of %s, want %s (%s)", got, want, label)
	}
}

func TestAPlayersEndTurnWaitsForTheQuestionOfTheirOwnRoll(t *testing.T) {
	t.Parallel()
	for _, q := range turnQuestions {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			f := newHalflingFavorFight(t)
			id := q.ask(t, f)
			wantResourceBlocked(t, f.endTurnOfToren(t, f.caio, newKey()), q.reason)
			f.wantTurnOf(t, "Toren")
			if _, err := f.answerHeldRoll(t, f.caio, id, q.answer); err != nil {
				t.Fatalf("AnswerHeldRoll() error = %v", err)
			}
			if err := f.endTurnOfToren(t, f.caio, newKey()); err != nil {
				t.Fatalf("EndTurn() after the answer error = %v", err)
			}
			f.wantTurnOf(t, "Pensantus")
		})
	}
}

// The master's EndTurn passes the turn and drops the question; the same EndTurn sent again does it once.
func TestTheMastersEndTurnDropsTheQuestionAndGivesTheInspirationBack(t *testing.T) {
	t.Parallel()
	for _, q := range turnQuestions {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			f := newHalflingFavorFight(t)
			id := q.ask(t, f)
			key := newKey()
			for range 2 {
				if err := f.endTurnOfToren(t, f.master, key); err != nil {
					t.Fatalf("the master's EndTurn() error = %v", err)
				}
			}
			f.wantTurnOf(t, "Pensantus")
			wantQuestionOver(t, f.favorParty, id, true)
			nobodyHasQuestions(t, f.armed)
		})
	}
}

// pensantusAsks has Ana's halfling roll a 1 in a group check while it is Toren's turn: a Lucky question of another combatant.
func pensantusAsks(t *testing.T, f *favorFight) string {
	t.Helper()
	check := f.mustRequestGroup(t, func(r *playv1.RequestGroupCheckRequest) { r.CharacterIds = []string{f.pens.GetId()} })
	f.h.roller.queue(1)
	res, err := f.rollGroupWith(t, f.ana, check.GetId(), rollIn())
	if err != nil || res.GetHeldRollOffer().GetLucky() == nil {
		t.Fatalf("Pensantus's group check = %v, %v; want the Lucky question", res, err)
	}
	return res.GetHeldRollOffer().GetHoldId()
}

func (f *favorFight) wantStillAsked(t *testing.T, holdID string) {
	t.Helper()
	if !slices.ContainsFunc(f.listHeldRolls(t, f.ana), func(o *playv1.HeldRollOffer) bool { return o.GetHoldId() == holdID }) {
		t.Errorf("Ana no longer lists her question %s", holdID)
	}
}

// Another combatant's question does not hold Toren's turn and stays when it ends.
func TestAnotherCombatantsQuestionDoesNotHoldTheTurnAndStays(t *testing.T) {
	t.Parallel()
	t.Run("the player ends a turn with no question of their own", func(t *testing.T) {
		t.Parallel()
		f := newHalflingFavorFight(t)
		id := pensantusAsks(t, f)
		if err := f.endTurnOfToren(t, f.caio, newKey()); err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
		f.wantTurnOf(t, "Pensantus")
		f.wantStillAsked(t, id)
	})
	t.Run("the master ends a turn that has a question too", func(t *testing.T) {
		t.Parallel()
		f := newHalflingFavorFight(t)
		other := pensantusAsks(t, f)
		own := f.spentOnLucky(t)
		if err := f.endTurnOfToren(t, f.master, newKey()); err != nil {
			t.Fatalf("the master's EndTurn() error = %v", err)
		}
		f.wantTurnOf(t, "Pensantus")
		wantQuestionOver(t, f.favorParty, own, true)
		f.wantStillAsked(t, other)
		if _, err := f.answerHeldRoll(t, f.ana, other, luckyAnswer(2)); err != nil {
			t.Errorf("Ana's answer to her question error = %v", err)
		}
	})
}

// --- the window is answered another way ---

// otherAnswer is the master's answer to a save window that rolls nothing for the question that waits.
type otherAnswer struct {
	name   string
	window playv1.ReactionKind
	held   string // reaction_windows.kind
	hold   func(t *testing.T, die, spent bool) *savedHold
	answer func(t *testing.T, h *savedHold, windowID string)
}

var otherAnswers = []otherAnswer{
	{
		"the master keeps the concentration", playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE, "concentration_save", concentrationHold,
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.resolveConcentration(t, h.f.master, h.f.e, windowID, keepConcentration); err != nil {
				t.Fatalf("ResolveConcentrationSave(keep) error = %v", err)
			}
		},
	},
	{
		"the master skips the effect's save", playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE, "effect_save",
		func(t *testing.T, die, spent bool) *savedHold {
			t.Helper()
			h, _ := effectHold(t, die, spent)
			return h
		},
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.rollEffectSave(t, h.f.master, h.f.e, windowID, func(r *playv1.RollEffectSaveRequest) {
				r.Roll = &playv1.RollEffectSaveRequest_Skip{Skip: true}
			}); err != nil {
				t.Fatalf("RollEffectSave(skip) error = %v", err)
			}
		},
	},
}

func TestAQuestionIsForgottenWhenTheMasterAnswersItsWindowWithoutTheRoll(t *testing.T) {
	t.Parallel()
	for _, c := range otherAnswers {
		for _, k := range heldSaveKinds {
			t.Run(c.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				h := c.hold(t, k.die, k.spent)
				w := h.f.windowOf(t, h.f.master, c.window)
				if w == nil {
					t.Fatal("the save's window is not open")
				}
				c.answer(t, h, w.GetId())
				h.want(t, c.name, true)
				nobodyHasQuestions(t, h.f.armed)
			})
		}
	}
}

func TestTheQuestionOfAnotherWindowStaysWhenOneIsAnsweredWithoutTheRoll(t *testing.T) {
	t.Parallel()
	for _, c := range otherAnswers {
		for _, k := range heldSaveKinds {
			t.Run(c.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				w := c.hold(t, k.die, k.spent).second(t, c.held, true)
				c.answer(t, w.savedHold, w.a)
				w.want(t, c.name, true)
				if !w.f.holdExists(t, w.holdB) {
					t.Errorf("the question of the other window went with it")
				}
			})
		}
	}
}

// --- a contest the defender no longer answers ---

// defenderQuestion is a halfling Toren answering the Goblin's grapple with a roll that waits: a die, or the Lucky question of a 1.
// The d20s are two with the Inspiration (advantage). It returns the contest.
func defenderQuestion(t *testing.T, die, spent bool) (*savedHold, *cx, string) {
	t.Helper()
	f := newHalflingFavorFight(t)
	c := &cx{armed: f.armed, e: f.e}
	contest := c.goblinGrapple(t)
	face := 1
	if die {
		f.giveCombatantDie(t, "Toren", f.e)
		face = 3
	}
	faces := []int{face}
	if spent {
		f.give(t, f.toren)
		faces = append(faces, face)
	}
	f.h.roller.queue(faces...)
	res, err := f.caio.contests.RespondContest(t.Context(), connect.NewRequest(&playv1.RespondContestRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), IdempotencyKey: newKey(), ContestId: contest,
		Skill: playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, Roll: rollIn(), SpendFavor: spent,
	}))
	if err != nil || res.Msg.GetHeldRollOffer().GetHoldId() == "" {
		t.Fatalf("RespondContest() = %v, %v; want the question", res, err)
	}
	return &savedHold{f: f, who: "Toren", spent: spent, hasDie: die, id: res.Msg.GetHeldRollOffer().GetHoldId()}, c, contest
}

func TestTheDefendersQuestionIsForgottenWhenTheContestNoLongerWaitsForThem(t *testing.T) {
	t.Parallel()
	ways := []struct {
		name string
		do   func(t *testing.T, c *cx, contest string)
	}{
		{"the master closes the contest", func(t *testing.T, c *cx, contest string) {
			t.Helper()
			if _, err := c.closeWith(t, c.master, func(r *playv1.CloseContestRequest) { r.ContestId = contest }); err != nil {
				t.Fatalf("CloseContest() error = %v", err)
			}
		}},
		{"the defender leaves the roll to the master", func(t *testing.T, c *cx, contest string) {
			t.Helper()
			if _, err := c.caio.contests.RespondContest(t.Context(), connect.NewRequest(&playv1.RespondContestRequest{
				CampaignId: c.campaignID, EncounterId: c.e.GetId(), IdempotencyKey: newKey(), ContestId: contest,
				Skill: playv1.ContestSkill_CONTEST_SKILL_ATHLETICS, DeferToMaster: true,
			})); err != nil {
				t.Fatalf("RespondContest(leave to the master) error = %v", err)
			}
		}},
	}
	for _, w := range ways {
		for _, k := range heldSaveKinds {
			t.Run(w.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				h, c, contest := defenderQuestion(t, k.die, k.spent)
				w.do(t, c, contest)
				h.want(t, w.name, true)
				nobodyHasQuestions(t, h.f.armed)
			})
		}
	}
}

// --- a puzzle's hint ---

// hintQuestion is a Toren with a Bardic die whose try for a hint of a puzzle with a time limit waits for the die.
func hintQuestion(t *testing.T, spent bool) (p *puzzleTable, clock *movableClock, puzzleID, holdID string) {
	t.Helper()
	p = newPuzzleTable(t)
	clock = p.movableClock()
	puz := p.riddle(t, "A porta da Cripta pergunta", hintCheck("skill:investigation", 15),
		onWrong(func(o *playv1.PuzzleOnWrong) { o.TimeLimitSeconds = 300 }))
	p.show(t, puz.GetId())
	giveDieByRow(t, p.h, p.campaignID, p.toren.GetId())
	faces := []int{4}
	if spent {
		if err := favorPartyOf(t, p.armed).grant(p.toren.GetId()); err != nil {
			t.Fatalf("GrantFavor() error = %v", err)
		}
		faces = []int{4, 15}
	}
	p.h.roller.queue(faces...)
	res, err := p.pc(p.caio).TryPuzzleHint(t.Context(), connect.NewRequest(&playv1.TryPuzzleHintRequest{
		CampaignId: p.campaignID, PuzzleId: puz.GetId(), IdempotencyKey: newKey(), SpendFavor: spent,
		Roll: &playv1.TryPuzzleHintRequest_RollInApp{RollInApp: true},
	}))
	if err != nil || res.Msg.GetHeldRollOffer().GetDie() == nil {
		t.Fatalf("TryPuzzleHint() = %v, %v; want the die's question", res, err)
	}
	return p, clock, puz.GetId(), res.Msg.GetHeldRollOffer().GetHoldId()
}

func TestAHintQuestionGoesWhenThePuzzleHasNothingLeftToTry(t *testing.T) {
	t.Parallel()
	ends := []struct {
		name   string
		reason playv1.PuzzleBlockedReason
		end    func(t *testing.T, p *puzzleTable, clock *movableClock, puzzleID string)
	}{
		{
			"the master releases the last hint", playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_MORE_HINTS,
			func(t *testing.T, p *puzzleTable, _ *movableClock, puzzleID string) {
				t.Helper()
				for range 3 { // the riddle has three hints
					p.release(t, puzzleID)
				}
			},
		},
		{
			"the time runs out", playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_STOPPED,
			func(_ *testing.T, _ *puzzleTable, clock *movableClock, _ string) { clock.advance(10 * time.Minute) },
		},
	}
	for _, c := range ends {
		for _, spent := range []bool{false, true} {
			t.Run(c.name+map[bool]string{false: "", true: " with the Inspiration spent"}[spent], func(t *testing.T) {
				t.Parallel()
				p, clock, puzzleID, holdID := hintQuestion(t, spent)
				c.end(t, p, clock, puzzleID)
				_, err := p.answerHeldRoll(t, p.caio, holdID, dieAnswer(false))
				wantPuzzleBlocked(t, "the answer of the hint try", err, c.reason)
				wantQuestionOver(t, favorPartyOf(t, p.armed), holdID, spent)
				next := p.mustRequestGroup(t, nil)
				if _, err := p.rollGroup(t, p.caio, next.GetId(), 9); err != nil {
					t.Errorf("Toren's next check error = %v, want it accepted", err)
				}
			})
		}
	}
}

// The refusals that say a hint try, or an opportunity attack, has nothing left to answer make the question go. next is what the
// character may do about that roll afterwards; any other roll of theirs is accepted once the question is gone.
func TestHeldClosedIsForAHintNothingCanBeTriedForAndForAGoneOffer(t *testing.T) {
	t.Parallel()
	blocked := func(r playv1.PuzzleBlockedReason) error { return puzzleBlocked(r, "gone") }
	cases := []struct {
		name, next string
		err        error
	}{
		{"no hint is left", "no try again", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_MORE_HINTS)},
		{"a limit stopped the puzzle", "no try until the master resets it", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_STOPPED)},
		{"the puzzle has no hint check", "no try", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NO_HINT_CHECK)},
		{"the hint was tried", "no try again for this hint", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_HINT_ALREADY_TRIED)},
		{"the puzzle is not shown", "tries again once it is shown", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_NOT_SHOWN)},
		{"the puzzle is archived", "no try", blocked(playv1.PuzzleBlockedReason_PUZZLE_BLOCKED_REASON_ARCHIVED)},
		{"the opportunity offer is gone", "no attack for this offer", errOfferGone()},
	}
	for _, tc := range cases {
		t.Run(tc.name+" ("+tc.next+")", func(t *testing.T) {
			t.Parallel()
			if !heldClosed(tc.err) {
				t.Errorf("heldClosed(%v) = false, want the question to go", tc.err)
			}
		})
	}
}

// --- the target is hidden ---

// In a combat, "not found" may only mean the master hid the target: the question of an attack on it stays, with the Inspiration it
// spent, and the same answer is accepted once the target is shown again.
func TestAnAttackQuestionStaysWhileItsTargetIsHidden(t *testing.T) {
	t.Parallel()
	for _, q := range turnQuestions {
		t.Run(q.name, func(t *testing.T) {
			t.Parallel()
			f := newHalflingFavorFight(t)
			id := q.ask(t, f)
			f.hideGoblin(t, true)
			_, err := f.answerHeldRoll(t, f.caio, id, q.answer)
			wantCode(t, "the answer of an attack on a hidden creature", err, connect.CodeNotFound)
			if !f.holdExists(t, id) || f.favorHolds(t) {
				t.Fatalf("the hold is there = %v, the Inspiration is back = %v; want the question kept as it was", f.holdExists(t, id), f.favorHolds(t))
			}
			f.hideGoblin(t, false)
			if _, err := f.answerHeldRoll(t, f.caio, id, q.answer); err != nil {
				t.Fatalf("the answer after the creature is shown error = %v", err)
			}
			nobodyHasQuestions(t, f.armed)
		})
	}
}

func (f *favorFight) hideGoblin(t *testing.T, hidden bool) {
	t.Helper()
	if _, err := f.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: f.campaignID, EncounterId: f.e.GetId(), CombatantId: f.id(t, "Goblin"), IdempotencyKey: newKey(), Hidden: hidden,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(Goblin, %v) error = %v", hidden, err)
	}
}
