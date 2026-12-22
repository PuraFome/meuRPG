package leaktest

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The rows of a cut by two bards (Ana's and Caio's lore bards cut the skeleton's roll, and a third player, Bia, has no character in
// it): the skeleton's attack, its grapple and its Hide, each held for the bards and then for the skeleton's Bardic Inspiration die.
// No log, delta or stream event of a player holds a number of the master's completed lines, and no answer of a player holds the total
// the cut check came to. The needles are the numbers of the master's own lines, read as the positive control.

// completedCheck is the numbers of the master's completed line of a check: "13 → 8.".
var completedCheck = regexp.MustCompile(`\d+ → \d+\.`)

// twoCut is the table with two player bards, the third player and the streams of everyone.
type twoCut struct {
	*rollsTable
	bia      *person
	players  []*person
	watchers map[*person]*streamWatcher
}

// newTwoCut builds the table on the skeleton's turn, with its die.
func newTwoCut(t *testing.T) *twoCut {
	t.Helper()
	rt := newRollsTableWith(t, func(rt *rollsTable) {
		w := rt.world
		for _, hero := range []struct {
			owner *person
			c     *charactersv1.Character
		}{{w.ana, w.pens}, {w.caio, w.toren}} {
			sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
				BaseScores: &rulesv1.AbilityScores{Strength: 8, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 16}, RaceKey: "race:human",
				Classes:    []*charactersv1.ClassLevel{{ClassKey: "class:bard", Level: 3, Subclass: &charactersv1.ClassLevel_SubclassKey{SubclassKey: "subclass:lore"}}},
				WeaponKeys: []string{dagger}, CuttingWordsAsk: charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL,
			}}}
			must(hero.owner.characters.UpdateCharacter(t.Context(), rq(&charactersv1.UpdateCharacterRequest{
				CampaignId: w.campaign, CharacterId: hero.c.GetId(), Revision: hero.c.GetRevision(), Name: hero.c.GetName(), Sheet: sheet,
			})))
		}
	})
	tc := &twoCut{rollsTable: rt, bia: rt.newPerson("Bia")}
	rt.join(false, tc.bia)
	tc.players = []*person{rt.ana, rt.caio, tc.bia}
	must(rt.master.combat.MoveCombatant(t.Context(), rq(&playv1.MoveCombatantRequest{
		CampaignId: rt.campaign, EncounterId: rt.encounter.GetId(), CombatantId: rt.ids[labelPens], IdempotencyKey: newKey(), Col: 3, Row: 6, Forced: true,
	})))
	rt.toTurn("Esqueleto")
	rt.giveDie("Esqueleto")
	tc.watchers = map[*person]*streamWatcher{}
	for _, p := range tc.players {
		tc.watchers[p] = rt.watchStream(p)
	}
	return tc
}

// cutTwice has both bards cut the held roll and returns the question of the skeleton's die.
func (tc *twoCut) cutTwice(t *testing.T) *playv1.HeldRollOffer {
	t.Helper()
	for _, bard := range []*person{tc.ana, tc.caio} {
		win := windowOfKind(bard, tc.world, playv1.ReactionKind_REACTION_KIND_CUTTING_WORDS)
		if win == nil {
			t.Fatalf("%s has no Cutting Words window", bard.name)
		}
		must(bard.combat.AnswerReaction(t.Context(), rq(&playv1.AnswerReactionRequest{
			CampaignId: tc.campaign, EncounterId: tc.encounter.GetId(), WindowId: win.GetId(), Answer: playv1.ReactionChoice_REACTION_CHOICE_USE,
			Roll: &playv1.AnswerReactionRequest_Typed{Typed: 5}, IdempotencyKey: newKey(),
		})))
	}
	offers := tc.listHeld(tc.master)
	if len(offers) != 1 || offers[0].GetDie() == nil {
		t.Fatalf("the master's questions after the cuts = %v, want the skeleton's die", offers)
	}
	return offers[0]
}

// run holds the roll start makes, checks the lines before and after the master keeps the die, and looks in the log, the delta and
// the streams of the players. done matches the numbers of one completed line of the master's.
func (tc *twoCut) run(t *testing.T, start func(), done *regexp.Regexp, total func() int32) {
	t.Helper()
	start()
	offer := tc.cutTwice(t)
	waiting := map[*person][]reply{}
	held := map[*person]int64{}
	for _, p := range tc.players {
		waiting[p] = tc.answersTo(p)
		held[p] = tc.logOf(p).GetLastSeq()
		tc.neutralLines(t, p, "while the question waits", waiting[p])
	}
	tc.needle(t, "cut-pending-master-line", cutPendingNeedle, tc.readsOfLog(tc.master))

	must(tc.master.resources.AnswerHeldRoll(t.Context(), rq(&playv1.AnswerHeldRollRequest{
		CampaignId: tc.campaign, HoldId: offer.GetHoldId(), IdempotencyKey: newKey(),
		Answer: &playv1.AnswerHeldRollRequest_Die{Die: &playv1.DieAnswer{Use: false}},
	})))
	master := tc.readsOfLog(tc.master)
	fragments := done.FindAllString(string(logReplyOf(master).body), -1)
	if len(fragments) != 2 {
		t.Fatalf("the master's log holds %q, want two completed lines: %s", fragments, logReplyOf(master).body)
	}
	for _, f := range fragments {
		tc.needle(t, "cut-group-completed-master-line", strings.TrimSuffix(f, "."), master)
	}
	if total != nil {
		n := int64(total())
		tc.secrets.add(&canary{needle: itoa(n), kind: "cut-check-total", numeric: true, value: n, fields: []string{"total"}, readers: names([]*person{tc.master})})
	}
	after := map[*person][]reply{}
	for _, p := range tc.players {
		after[p] = tc.answersTo(p)
		if lines := reactionTexts(logReplyOf(after[p]).body); len(lines) != 2 {
			t.Errorf("%s reads %q after the answer, want the two lines", p.name, lines)
		}
		since := p.call(playv1connect.CombatServiceListCombatLogProcedure, &playv1.ListCombatLogRequest{CampaignId: tc.campaign, EncounterId: tc.encounter.GetId(), SinceSeq: held[p]})
		for _, f := range tc.inspect(p, since, nil) {
			t.Errorf("the delta of %s: %s", p.name, f)
		}
	}
	tc.checkNothingOf(t, "after the answer", after)
	tc.checkNothingOf(t, "while the question waited, against the numbers the answer wrote", waiting)
	tc.checkStreams(t)
}

// neutralLines checks a player reads two lines that say no more than that the roll went down.
func (tc *twoCut) neutralLines(t *testing.T, p *person, when string, rs []reply) {
	t.Helper()
	lines := reactionTexts(logReplyOf(rs).body)
	if len(lines) != 2 || !strings.HasSuffix(lines[0], "diminuiu.") || !strings.HasSuffix(lines[1], "diminuiu.") {
		t.Errorf("%s reads %q %s, want two lines that say the roll went down", p.name, lines, when)
	}
}

// checkStreams ends the combat and the session and looks in every event the players heard.
func (tc *twoCut) checkStreams(t *testing.T) {
	t.Helper()
	m := tc.master
	must(m.combat.EndEncounter(t.Context(), rq(&playv1.EndEncounterRequest{CampaignId: tc.campaign, EncounterId: tc.encounter.GetId(), IdempotencyKey: newKey()})))
	must(m.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: tc.campaign, GameSessionId: tc.session})))
	for p, sw := range tc.watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", p.name)
		}
		for _, ev := range sw.events {
			body, err := protojson.Marshal(ev)
			if err != nil {
				t.Fatalf("marshal an event: %v", err)
			}
			for _, f := range tc.inspect(p, reply{status: 200, body: body, msg: ev}, nil) {
				t.Errorf("%s: event %s: %s", p.name, eventCase(ev), f)
			}
		}
	}
}

// stateOf is the contests and the hide attempts as p reads them.
func (tc *twoCut) stateOf(p *person) *playv1.GetContestStateResponse {
	return must(p.contests.GetContestState(tc.t.Context(), rq(&playv1.GetContestStateRequest{CampaignId: tc.campaign, EncounterId: tc.encounter.GetId()})))
}

// answersTo are what p reads of the combat, its log and its contests now.
func (tc *twoCut) answersTo(p *person) []reply {
	rs := tc.readsOfLog(p)
	return append(rs, p.call(playv1connect.ContestServiceGetContestStateProcedure, &playv1.GetContestStateRequest{CampaignId: tc.campaign, EncounterId: tc.encounter.GetId()}))
}

// d20Typed is a check's d20 typed from a real die.
func d20Typed(face int32) *playv1.CheckRollInput {
	return &playv1.CheckRollInput{Roll: &playv1.CheckRollInput_D20Faces{D20Faces: &playv1.D20Faces{Faces: []int32{face}}}}
}

// The players read neither the numbers of the two lines of an attack cut twice.
func TestAnAttackCutByTwoBardsReachesPlayersWithNoNumbers(t *testing.T) {
	tc := newTwoCut(t)
	tc.run(t, func() {
		key := ""
		for _, a := range tc.optionsOf(tc.master, "Esqueleto").GetOptions().GetAttacks() {
			if a.GetEnabled() && a.GetAttack().GetKey() != "" && a.GetAttack().GetSaveDc() == 0 {
				key = a.GetAttack().GetKey()
				break
			}
		}
		if held := tc.mustAttack(tc.master, "Esqueleto", key, labelToren, []int32{18}, nil); !held.GetRoll().GetHeldForReaction() {
			t.Fatalf("the skeleton's attack = %v, want it held for the bards", held.GetRoll())
		}
	}, completedCut, nil)
}

// The players read neither the numbers of the lines of a cut grapple nor the total the check came to.
func TestAContestCutByTwoBardsReachesPlayersWithNoNumbers(t *testing.T) {
	tc := newTwoCut(t)
	tc.run(t, func() {
		must(tc.master.contests.StartContest(t.Context(), rq(&playv1.StartContestRequest{
			CampaignId: tc.campaign, EncounterId: tc.encounter.GetId(), IdempotencyKey: newKey(), Roll: d20Typed(13),
			InitiatorId: tc.ids["Esqueleto"], TargetId: tc.ids[labelToren], Purpose: playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE,
		})))
	}, completedCheck, func() int32 {
		return tc.stateOf(tc.master).GetContests()[0].GetInitiatorRoll().GetTotal()
	})
}

// The same for a Hide.
func TestAHideCutByTwoBardsReachesPlayersWithNoNumbers(t *testing.T) {
	tc := newTwoCut(t)
	tc.run(t, func() {
		must(tc.master.contests.Hide(t.Context(), rq(&playv1.HideRequest{
			CampaignId: tc.campaign, EncounterId: tc.encounter.GetId(), IdempotencyKey: newKey(), Roll: d20Typed(13), CombatantId: tc.ids["Esqueleto"],
		})))
	}, completedCheck, func() int32 {
		return tc.stateOf(tc.master).GetHideAttempts()[0].GetRoll().GetTotal()
	})
}
