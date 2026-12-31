package play

import (
	"maps"
	"regexp"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
)

// An NPC takes the standard actions Dash, Disengage, Dodge, Hide and Help on the master's hand (#1154). The fixture is
// the arena of the Hide tests (newSneaks). These tests need the database (MEURPG_TEST_DATABASE_URL).

const (
	npcDash      = "standard:dash"
	npcDisengage = "standard:disengage"
	npcDodge     = "standard:dodge"
)

// npcTurn is the arena on the Hobgoblin's turn.
func npcTurn(t *testing.T) (*armed, *cx) {
	t.Helper()
	a := newSneaks(t)
	c := a.arena(t, arenaPlan{})
	c.advance(t, c.hob)
	return a, c
}

// npcActs calls the Hobgoblin's action of the key as u, confirming the rules given.
func npcActs(t *testing.T, a *armed, c *cx, u *user, key string, confirmed ...playv1.MasterRule) error {
	t.Helper()
	switch key {
	case contestrule.ActionHide:
		_, err := c.hide(t, u, c.hob, "", 10, confirmed...)
		return err
	case contestrule.ActionHelp:
		_, err := c.help(t, u, c.hob, func(r *playv1.HelpRequest) {
			r.Kind, r.AllyId, r.TaskKey, r.ConfirmedRules = playv1.HelpKind_HELP_KIND_CHECK, c.id(t, "Goblin"), "skill:stealth", confirmed
		})
		return err
	}
	_, err := a.takeActionRaw(t, u, c.refresh(t), c.hob, key, func(r *playv1.TakeActionRequest) { r.ConfirmedRules = confirmed })
	return err
}

// npcLeft says whether the action left what it leaves on the Hobgoblin.
func npcLeft(t *testing.T, c *cx, key string) bool {
	t.Helper()
	who := c.combatant(t, c.master, c.hob)
	switch key {
	case npcDash:
		return who.GetDashed()
	case npcDisengage:
		return who.GetDisengaged()
	case npcDodge:
		return slices.ContainsFunc(who.GetStates(), func(s *playv1.CombatantEffect) bool {
			return s.GetKind() == playv1.CombatantStateKind_COMBATANT_STATE_KIND_DODGING
		})
	case contestrule.ActionHide:
		h := c.state(t, c.master).GetHideAttempts()
		return len(h) == 1 && h[0].GetHiderId() == who.GetId() && h[0].GetStatus() == playv1.HideAttemptStatus_HIDE_ATTEMPT_STATUS_PENDING
	}
	h := c.state(t, c.master).GetHelps()
	return len(h) == 1 && h[0].GetHelperId() == who.GetId()
}

var npcActions = []string{npcDash, npcDisengage, npcDodge, contestrule.ActionHide, contestrule.ActionHelp}

// Each of the five actions leaves its mark and spends the NPC's action; a player's call is refused.
func TestAnNPCTakesTheStandardActions(t *testing.T) {
	t.Parallel()
	for _, key := range npcActions {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			a, c := npcTurn(t)
			wantCode(t, "a player's "+key+" of an NPC", npcActs(t, a, c, a.caio, key), connect.CodePermissionDenied)
			if c.combatant(t, c.master, c.hob).GetActionUsed() || npcLeft(t, c, key) {
				t.Fatal("a refused call spent the action or left its mark")
			}
			if err := npcActs(t, a, c, a.master, key); err != nil {
				t.Fatalf("the master's %s: %v", key, err)
			}
			if !c.combatant(t, c.master, c.hob).GetActionUsed() || !npcLeft(t, c, key) {
				t.Errorf("after %s: action used %v, mark left %v, want both", key, c.combatant(t, c.master, c.hob).GetActionUsed(), npcLeft(t, c, key))
			}
		})
	}
}

// With the action spent the master is warned, and may go ahead.
func TestAnNPCsSpentActionWarnsTheMaster(t *testing.T) {
	t.Parallel()
	for _, key := range npcActions {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			a, c := npcTurn(t)
			first := map[bool]string{false: npcDash, true: npcDodge}[key == npcDash]
			if err := npcActs(t, a, c, a.master, first); err != nil {
				t.Fatalf("the first action %s: %v", first, err)
			}
			wantOnlyRule(t, "a second action", npcActs(t, a, c, a.master, key), ruleActionUsed)
			if npcLeft(t, c, key) {
				t.Errorf("a warned %s left its mark", key)
			}
			if err := npcActs(t, a, c, a.master, key, ruleActionUsed); err != nil {
				t.Fatalf("%s going ahead: %v", key, err)
			}
			if !npcLeft(t, c, key) {
				t.Errorf("%s confirmed by the master left no mark", key)
			}
		})
	}
}

// contestLines are the log entries u reads with the line and the actor.
func (c *cx) contestLines(t *testing.T, u *user, line playv1.ContestLogLine, actor string) []*playv1.CombatLogEntry {
	t.Helper()
	id := c.id(t, actor)
	return slices.DeleteFunc(contestLogEntries(c.log(t, u, c.e)), func(e *playv1.CombatLogEntry) bool {
		return e.GetContest().GetLine() != line || e.GetActorId() != id
	})
}

func (c *cx) players() map[string]*user {
	return map[string]*user{"Toren's player": c.caio, "Pensantus's player": c.ana, "Brisa's player": c.bia}
}

// setHidden hides or shows a combatant as the master.
func (c *cx) setHidden(t *testing.T, label string, hidden bool) {
	t.Helper()
	if _, err := c.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, label), IdempotencyKey: newKey(), Hidden: hidden,
	})); err != nil {
		t.Fatalf("SetCombatantHidden(%s) error = %v", label, err)
	}
}

// hearsLog reads what a stream heard up to the marker and says whether the log changed.
func hearsLog(t *testing.T, a *armed, w *watcher) bool {
	t.Helper()
	a.master.markCurrentMap(t, a.campaignID, a.mapID, w)
	return slices.ContainsFunc(w.beforeMarker(t), func(ev *playv1.WatchGameSessionResponse) bool { return ev.GetCombatLogChanged() != nil })
}

// The Hide of an NPC the players see is a line of theirs ("tentou se esconder"), with no total, and their streams are
// told; what the master decides of it stays the master's.
func TestPlayersReadTheHideOfAnNPCTheySee(t *testing.T) {
	t.Parallel()
	a, c := npcTurn(t)
	w := a.ana.watch(t, a.campaignID)
	w.ready(t)
	tried := c.mustHide(t, a.master, c.hob, "", 15)
	if !hearsLog(t, a, w) {
		t.Error("a player's stream was not told of the line")
	}
	c.mustResolveHide(t, tried.GetId(), nil)
	for who, u := range c.players() {
		lines := c.contestLines(t, u, playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED, c.hob)
		if len(lines) != 1 {
			t.Errorf("%s reads %d lines of the Hide, want 1", who, len(lines))
		} else if lines[0].GetAttackRoll() != nil {
			t.Errorf("%s reads a roll on the line: %v", who, lines[0])
		}
		if got := c.contestLines(t, u, playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_APPLIED, c.hob); len(got) != 0 {
			t.Errorf("%s reads the master's decision: %v", who, got)
		}
	}
}

// Nothing of a Hide reaches a player when the NPC is hidden from them, and a character's Hide reads as before: no line.
func TestPlayersReadNoHideOfAHiddenNPCOrOfACharacter(t *testing.T) {
	t.Parallel()
	a := newSneaks(t)
	c := a.arena(t, arenaPlan{})
	c.mustHide(t, a.caio, "Toren", "", 10)
	c.advance(t, "Goblin")
	c.setHidden(t, "Goblin", true)
	w := a.ana.watch(t, a.campaignID)
	w.ready(t)
	c.mustHide(t, a.master, "Goblin", "", 15)
	if hearsLog(t, a, w) {
		t.Error("a player's stream was told of a hidden NPC's Hide")
	}
	for who, u := range c.players() {
		for _, e := range contestLogEntries(a.log(t, u, c.e)) {
			if e.GetContest().GetLine() == playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED {
				t.Errorf("%s reads a Hide line: %v", who, e)
			}
		}
	}
}

// "NPC" is the combatant's kind, not a missing player: a character whose player deleted the account, and a player's
// creature with no owner, keep their Hide the master's alone.
func TestPlayersReadNoHideOfACombatantWithNoPlayer(t *testing.T) {
	t.Parallel()
	for name, set := range map[string]func(t *testing.T) (*cx, string){
		"a character whose account was deleted": func(t *testing.T) (*cx, string) {
			t.Helper()
			a := newSneaks(t)
			c := a.arena(t, arenaPlan{})
			a.execSQL(t, `UPDATE characters SET player_user_id = NULL WHERE id = $1`, a.toren.GetId())
			a.execSQL(t, `UPDATE combatants SET user_id = NULL WHERE id = $1`, a.id(t, "Toren"))
			return c, "Toren"
		},
		"a creature with no owner": func(t *testing.T) (*cx, string) {
			t.Helper()
			a := newArmed(t)
			a.give(t, a.toren, longSnake, longSnakeLabel)
			c := a.arenaWithOwn(t, longSnakeLabel, arenaPlan{at: map[string][2]int32{longSnakeLabel: {10, 3}}})
			c.e = a.toTurnOf(t, c.e, longSnakeLabel)
			a.execSQL(t, `UPDATE combatants SET user_id = NULL WHERE id = $1`, a.id(t, longSnakeLabel))
			return c, longSnakeLabel
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, hider := set(t)
			w := c.ana.watch(t, c.campaignID)
			w.ready(t)
			c.mustHide(t, c.master, hider, "", 15)
			if hearsLog(t, c.armed, w) {
				t.Error("a player's stream was told of the Hide")
			}
			for who, u := range c.players() {
				if got := c.contestLines(t, u, playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED, hider); len(got) != 0 {
					t.Errorf("%s reads the Hide: %v", who, got)
				}
			}
		})
	}
}

// On a map with the fog of war, the line of an NPC's Hide is the players' who saw the NPC.
func TestRN10_FogAnNPCsHideIsReadByThoseWhoSeeIt(t *testing.T) {
	t.Parallel()
	const captain = "Capitão Goblin"
	f := newFogCave(t)
	f.fight(t)
	f.stage(t) // the captain is seen by Pensantus's darkvision and not by Toren's torch
	e := f.passTo(t, f.get(t, f.master), captain)
	f.h.roller.queue(10)
	if _, err := f.master.contests.Hide(t.Context(), connect.NewRequest(&playv1.HideRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), CombatantId: f.id(t, captain), IdempotencyKey: newKey(), Roll: rollIn(),
	})); err != nil {
		t.Fatalf("Hide(%s) error = %v", captain, err)
	}
	for who, tc := range map[string]struct {
		u    *user
		want int
	}{"Pensantus's player": {f.ana, 1}, "Toren's player": {f.caio, 0}} {
		var got int
		for _, l := range contestLogEntries(f.log(t, tc.u, e)) {
			if l.GetContest().GetLine() == playv1.ContestLogLine_CONTEST_LOG_LINE_HIDE_TRIED {
				got++
			}
		}
		if got != tc.want {
			t.Errorf("%s reads %d Hide lines, want %d", who, got, tc.want)
		}
	}
}

var wireTime = regexp.MustCompile(`"\d{4}-\d{2}-\d{2}T[^"]*"`)

// hideReads is what the players and the table screen read of an NPC's Hide, with ids as labels and times blanked:
// pending, then decided (refused or applied). The keys say who read what.
func hideReads(t *testing.T, refuse bool) (pending, decided map[string]string) {
	t.Helper()
	a, c := npcTurn(t)
	if _, err := a.setScreen(a.master, 0, false, kCombat); err != nil {
		t.Fatalf("SetTableScreen() error = %v", err)
	}
	names := map[string]string{}
	for _, m := range a.get(t, a.master).GetCombatants() {
		names[m.GetId()] = m.GetLabel()
	}
	text := func(m proto.Message) string { return wireTime.ReplaceAllString(jsonOfMessage(m, names), `"at"`) }
	clock := newScreenClock()
	a.h.svc.live.ScreenAfter = clock.after
	tv := a.watchScreen(t, a.master)
	tv.ready(t)
	streams := map[string]*watcher{}
	for who, u := range c.players() {
		streams[who] = u.watch(t, a.campaignID)
		streams[who].ready(t)
	}
	read := func() map[string]string {
		out := map[string]string{}
		clock.fire(t)
		out["table screen stream"] = text(tv.next(t))
		a.master.markCurrentMap(t, a.campaignID, a.mapID, slices.Collect(maps.Values(streams))...)
		readStreams(t, out, streams, text)
		for who, p := range map[string]struct {
			u   *user
			own string
		}{"Toren": {c.caio, "Toren"}, "Pensantus": {c.ana, "Pensantus"}, "Brisa": {c.bia, "Brisa"}} {
			out[who+" log"] = text(a.log(t, p.u, c.e))
			out[who+" state"] = text(c.state(t, p.u))
			out[who+" combat"] = text(a.get(t, p.u))
			// Left out by name, `roll_mode` and `sources` of the hider as a target: a hidden creature is attacked
			// with disadvantage, and the player reads it and why, as on any hiding (the rule of the roll stands).
			opts := a.mustOptions(t, p.u, c.refresh(t), p.own)
			blankRollOf(opts, c.id(t, c.hob))
			out[who+" options"] = text(opts)
		}
		out["table screen"] = text(a.mustGetScreen(t))
		return out
	}
	tried := c.mustHide(t, a.master, c.hob, "", 15)
	pending = read()
	c.mustResolveHide(t, tried.GetId(), func(r *playv1.ResolveHideRequest) {
		if refuse {
			r.Refuse, r.Refusal = true, "Sem onde se esconder."
		}
	})
	return pending, read()
}

// blankRollOf takes the roll mode and its sources off the target of the id in every attack of opts.
func blankRollOf(opts *playv1.GetTurnOptionsResponse, id string) {
	for _, at := range opts.GetAttackTargets() {
		for _, tg := range at.GetTargets() {
			if tg.GetCombatantId() == id {
				tg.RollMode, tg.Sources = playv1.RollMode_ROLL_MODE_UNSPECIFIED, nil
			}
		}
	}
}

// readStreams puts in out what each stream heard up to the marker.
func readStreams(t *testing.T, out map[string]string, streams map[string]*watcher, text func(proto.Message) string) {
	t.Helper()
	for who, w := range streams {
		for i, ev := range w.beforeMarker(t) {
			out[who+" stream "+string(rune('a'+i))] = text(ev)
		}
	}
}

func sameReads(t *testing.T, what string, applied, refused map[string]string) {
	t.Helper()
	if len(applied) != len(refused) {
		t.Errorf("%s: %d reads when applied, %d when refused", what, len(applied), len(refused))
	}
	for k, v := range applied {
		if refused[k] != v {
			t.Errorf("%s, %s differs:\n applied %s\n refused %s", what, k, v, refused[k])
		}
	}
}

// Leak row: a player and the table screen cannot tell an NPC's Hide that was applied from one that was refused.
func TestRN10_APlayerCannotTellAnNPCsHideThatWorkedFromOneThatFailed(t *testing.T) {
	t.Parallel()
	appliedPending, applied := hideReads(t, false)
	refusedPending, refused := hideReads(t, true)
	sameReads(t, "pending", appliedPending, refusedPending)
	sameReads(t, "decided", applied, refused)
	// The pending moment tells no less than the decision: the same log and contest state.
	for _, k := range []string{"Toren log", "Toren state", "Brisa log", "Brisa state"} {
		if appliedPending[k] != applied[k] {
			t.Errorf("%s changed with the decision:\n %s\n %s", k, appliedPending[k], applied[k])
		}
	}
}

// helpedLines is how many Help lines u reads.
func (c *cx) helpedLines(t *testing.T, u *user) int {
	t.Helper()
	var n int
	for _, e := range contestLogEntries(c.log(t, u, c.e)) {
		if e.GetContest().GetLine() == playv1.ContestLogLine_CONTEST_LOG_LINE_HELPED {
			n++
		}
	}
	return n
}

func (c *cx) wantHelpedLines(t *testing.T, when string, want int) {
	t.Helper()
	for who, u := range c.players() {
		if got := c.helpedLines(t, u); got != want {
			t.Errorf("%s: %s reads %d Help lines, want %d", when, who, got, want)
		}
	}
	if got := c.helpedLines(t, c.master); got != 1 {
		t.Errorf("%s: the master reads %d Help lines, want 1", when, got)
	}
}

// A Help whose ally a player does not see gives them no line.
func TestAHelpToAnAllyThePlayersDoNotSeeGivesThemNoLine(t *testing.T) {
	t.Parallel()
	a, c := npcTurn(t)
	c.setHidden(t, "Goblin", true)
	if err := npcActs(t, a, c, a.master, contestrule.ActionHelp); err != nil {
		t.Fatalf("Help: %v", err)
	}
	c.wantHelpedLines(t, "a hidden ally", 0)
}

// A Help with an attack against a creature the players do not see, when it is given or later, gives them no line.
func TestAHelpAgainstATargetThePlayersDoNotSeeGivesThemNoLine(t *testing.T) {
	t.Parallel()
	for name, hiddenFirst := range map[string]bool{"hidden when given": true, "hidden later": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newSneaks(t)
			c := a.arena(t, arenaPlan{at: map[string][2]int32{"Brisa": {5, 3}}})
			c.advance(t, "Brisa")
			if hiddenFirst {
				c.setHidden(t, c.hob, true)
			}
			helped(t)(c.helpAttack(t, a.master, "Brisa", "Toren", c.hob))
			if !hiddenFirst {
				c.wantHelpedLines(t, "while the target is seen", 1)
				c.setHidden(t, c.hob, true)
			}
			c.wantHelpedLines(t, "with the target hidden", 0)
			// A line given when the target was hidden never comes back; one hidden later does, as an actor's or a target's.
			c.setHidden(t, c.hob, false)
			c.wantHelpedLines(t, "with the target revealed", map[bool]int{false: 1, true: 0}[hiddenFirst])
		})
	}
}

// helpAgainstTheHobgoblin is Brisa's Help for Toren against the Hobgoblin the players see.
func helpAgainstTheHobgoblin(t *testing.T) (*armed, *cx) {
	t.Helper()
	a := newSneaks(t)
	c := a.arena(t, arenaPlan{at: map[string][2]int32{"Brisa": {5, 3}}})
	c.advance(t, "Brisa")
	helped(t)(c.helpAttack(t, a.master, "Brisa", "Toren", c.hob))
	c.wantHelpedLines(t, "while the target is seen", 1)
	return a, c
}

// An aimed creature the master took out keeps its name, as an actor or a target does (#1909): the players' line stays, unless
// the creature was hidden when it left.
func TestAHelpAgainstATargetThatLeftTheCombatReadsAsBefore(t *testing.T) {
	t.Parallel()
	for name, hiddenFirst := range map[string]bool{"removed while seen": false, "hidden then removed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, c := helpAgainstTheHobgoblin(t)
			if hiddenFirst {
				c.setHidden(t, c.hob, true)
			}
			if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
				CampaignId: c.campaignID, EncounterId: c.e.GetId(), CombatantId: c.id(t, c.hob), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("RemoveCombatant(%s) error = %v", c.hob, err)
			}
			c.wantHelpedLines(t, "with the target gone", map[bool]int{false: 1, true: 0}[hiddenFirst])
		})
	}
}

// Hiding the aimed creature takes a line a player holds, so their next read since that line is the whole log again.
func TestAHelpsLineLeavesTheDeltaLogWhenItsAimedCreatureIsHidden(t *testing.T) {
	t.Parallel()
	a, c := helpAgainstTheHobgoblin(t)
	since := func(n int64) *playv1.ListCombatLogResponse {
		t.Helper()
		res, err := a.ana.combat.ListCombatLog(t.Context(), connect.NewRequest(&playv1.ListCombatLogRequest{CampaignId: a.campaignID, EncounterId: c.e.GetId(), SinceSeq: n}))
		if err != nil {
			t.Fatalf("ListCombatLog(since %d) error = %v", n, err)
		}
		return res.Msg
	}
	held := a.log(t, a.ana, c.e).GetLastSeq()
	if held == 0 || since(held).GetFull() {
		t.Fatalf("before the hiding: last_seq = %d, want a number with nothing new after it", held)
	}
	c.setHidden(t, c.hob, true)
	got := since(held)
	if !got.GetFull() {
		t.Errorf("after the hiding the answer is a delta, and the player keeps the Help line: %v", got)
	}
	for _, e := range contestLogEntries(got) {
		if e.GetContest().GetLine() == playv1.ContestLogLine_CONTEST_LOG_LINE_HELPED {
			t.Errorf("the answer has the Help line: %v", e)
		}
	}
}

// On a map with the fog of war, a Help with an attack is read by those who saw the creature it is aimed at.
func TestRN10_FogAHelpIsReadByThoseWhoSeeTheAimedCreature(t *testing.T) {
	t.Parallel()
	const captain = "Capitão Goblin"
	f := newFogCave(t)
	f.fight(t)
	f.stage(t) // the captain is seen by Pensantus's darkvision and not by Toren's torch
	e := f.get(t, f.master)
	if _, err := f.master.contests.Help(t.Context(), connect.NewRequest(&playv1.HelpRequest{
		CampaignId: f.campaignID, EncounterId: e.GetId(), IdempotencyKey: newKey(), CombatantId: f.id(t, "Toren"),
		Kind: playv1.HelpKind_HELP_KIND_ATTACK, AllyId: f.id(t, "Brisa"), TargetId: f.id(t, captain), ConfirmedRules: []playv1.MasterRule{ruleReach},
	})); err != nil {
		t.Fatalf("Help against %s error = %v", captain, err)
	}
	for who, tc := range map[string]struct {
		u    *user
		want int
	}{"the master": {f.master, 1}, "Pensantus's player": {f.ana, 1}, "Toren's player": {f.caio, 0}, "Brisa's player": {f.bia, 0}} {
		var got int
		for _, l := range contestLogEntries(f.log(t, tc.u, e)) {
			if l.GetContest().GetLine() == playv1.ContestLogLine_CONTEST_LOG_LINE_HELPED {
				got++
			}
		}
		if got != tc.want {
			t.Errorf("%s reads %d Help lines, want %d", who, got, tc.want)
		}
	}
}

// The master's Desfazer takes an NPC's Dodge back whole.
func TestUndoKindActionTakenByAnNPCDodging(t *testing.T) {
	t.Parallel()
	a, c := npcTurn(t)
	w := newUndoWatch(t, a)
	w.run(t, "the Hobgoblin's Dodge", nil, func() {
		if err := npcActs(t, a, c, a.master, npcDodge); err != nil {
			t.Fatalf("Dodge: %v", err)
		}
	})
}

// An NPC's Hide (tried, then applied) and its Help are not actions Desfazer takes back, as a character's are not: the
// master reveals the hider or clears the Help, and nothing older is offered in their place.
func TestAnNPCsHideAndHelpCloseTheUndo(t *testing.T) {
	t.Parallel()
	for _, key := range []string{contestrule.ActionHide, contestrule.ActionHelp} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			a, c := npcTurn(t)
			if err := npcActs(t, a, c, a.master, key); err != nil {
				t.Fatalf("%s: %v", key, err)
			}
			if key == contestrule.ActionHide {
				c.mustResolveHide(t, c.state(t, a.master).GetHideAttempts()[0].GetId(), nil)
			}
			if id := a.log(t, a.master, c.e).GetUndoableEventId(); id != "" {
				t.Errorf("after %s Desfazer offers %s, want nothing", key, id)
			}
		})
	}
}
