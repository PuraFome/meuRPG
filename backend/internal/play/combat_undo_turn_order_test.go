package play

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of the end that began a round gives back the order, each total, each correction that waited
// and each notice (#1850). These tests need the database.

// fixThatWaits corrects label to a total that only comes into force with the next round.
func (a *armed) fixThatWaits(t *testing.T, label string) {
	t.Helper()
	for _, total := range []int32{1, 99} {
		if a.previewFix(t, label, total).GetFromRound() > 0 {
			a.fix(t, label, total)
			return
		}
	}
	t.Fatalf("no total of %s waits for the round", label)
}

// toTheRoundsLastTurn passes turns until the last of the order is on turn, alone or the last of a shared turn to end.
func (a *armed) toTheRoundsLastTurn(t *testing.T) {
	t.Helper()
	for range 40 {
		e := a.get(t, a.master)
		order := labels(e)
		acting := len(e.GetTurnGroupIds())
		for _, c := range e.GetCombatants() {
			if c.GetTurnPartEnded() {
				acting--
			}
		}
		if acting == 1 && slices.Contains(strings.Split(group(e), ","), order[len(order)-1]) {
			return
		}
		a.pass(t)
	}
	t.Fatal("the last turn of the round never came")
}

// nextRounds is next_round_ids as the master and as Toren's player read it.
func (a *armed) nextRounds(t *testing.T) string {
	t.Helper()
	return a.nextRoundOf(t, a.master) + " | " + a.nextRoundOf(t, a.caio)
}

// wantOnceARound passes turns from the round that is starting and requires each who is standing once in it and in the
// next one.
func (a *armed) wantOnceARound(t *testing.T) {
	t.Helper()
	e := a.get(t, a.master)
	var want []string
	for _, c := range e.GetCombatants() {
		if !c.GetDefeated() {
			want = append(want, c.GetLabel())
		}
	}
	slices.Sort(want)
	first, last := e.GetRound(), ""
	acted := map[int32][]string{}
	for range 40 {
		if e.GetRound() > first+1 {
			break
		}
		if turn := fmt.Sprintf("%d:%s", e.GetRound(), group(e)); turn != last {
			acted[e.GetRound()] = append(acted[e.GetRound()], strings.Split(group(e), ",")...)
			last = turn
		}
		e = a.pass(t)
	}
	for round := first; round <= first+1; round++ {
		if got := slices.Sorted(slices.Values(acted[round])); !slices.Equal(got, want) {
			t.Errorf("round %d was played by %v, want each of %v once", round, got, want)
		}
	}
}

// orderGoesBack ends the turn that changes the round, by end, takes the end back under watch, ends it again and plays on.
func (a *armed) orderGoesBack(t *testing.T, end func()) {
	t.Helper()
	w := newUndoWatch(t, a)
	round := a.get(t, a.master).GetRound()
	next := a.nextRounds(t)
	w.run(t, "the end that changed the round", nil, func() {
		end()
		if got := a.get(t, a.master).GetRound(); got != round+1 {
			t.Fatalf("round = %d, want %d: the case is not the one under test", got, round+1)
		}
	})
	if got := a.nextRounds(t); got != next {
		t.Errorf("the next round after the undo = %q, want %q", got, next)
	}
	end()
	a.wantOnceARound(t)
}

func (a *armed) masterEnds(t *testing.T) func() {
	t.Helper()
	return func() { a.mustEndTurn(t, a.master, a.get(t, a.master)) }
}

func TestUndoTurnOrder_ACorrectionThatWaitedWaitsAgain(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		during string
		label  string
		total  int32
		next   string
	}{
		"to be first":              {"Goblin", "Capitão Goblin", 30, "Capitão Goblin,Toren,Brisa,Pensantus,Goblin"},
		"to leave the first place": {"Capitão Goblin", "Toren", 3, "Brisa,Pensantus,Goblin,Capitão Goblin,Toren"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			a.turnTo(t, 2, tc.during)
			a.fix(t, tc.label, tc.total)
			if got := a.nextRoundOf(t, a.master); got != tc.next {
				t.Fatalf("the next round = %q, want %q", got, tc.next)
			}
			a.turnTo(t, 2, "Capitão Goblin")
			a.orderGoesBack(t, a.masterEnds(t))
		})
	}
}

// The notice of a correction in force ends when its creature's turn starts, in the middle of a round too.
func TestUndoTurnOrder_TheNoticeOfACorrectionGoesBack(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Brisa")
	a.fix(t, "Goblin", 13)
	if !byLabel(t, a.get(t, a.master), "Goblin").GetInitiativeCorrected() {
		t.Fatal("the Goblin has no notice: the case is not the one under test")
	}
	theEndGoesBack(t, a, a.get(t, a.master), newUndoWatch(t, a))
	if !byLabel(t, a.get(t, a.master), "Goblin").GetInitiativeCorrected() {
		t.Error("the notice did not come back with the end")
	}
}

func TestUndoTurnOrder_ASummonOfThree(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	res, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 8}
		r.Summon = &playv1.SummonChoice{Option: 2, CreatureKeys: []string{"monster:ape", "monster:ape", "monster:ape", "monster:ape"}}
	})
	if err != nil {
		t.Fatalf("CastSpell(conjure animals) error = %v", err)
	}
	ids := res.GetSummonedCombatantIds()
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: ids[3], IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	a.toTheRoundsLastTurn(t)
	a.fixThatWaits(t, byLabelID(t, a.get(t, a.master), ids[0]))
	a.orderGoesBack(t, a.masterEnds(t))
}

func TestUndoTurnOrder_ARiddenMount(t *testing.T) {
	t.Parallel()
	t.Run("the controlled mount goes with its rider's correction", func(t *testing.T) {
		t.Parallel()
		c := newCave(t)
		c.fight(t)
		c.steed(t)
		c.mustMount(t, c.caio, "Toren", "Ogro")
		c.toTheRoundsLastTurn(t)
		c.fixThatWaits(t, "Toren")
		c.orderGoesBack(t, c.masterEnds(t))
	})
	t.Run("its own total waits in its prior initiative", func(t *testing.T) {
		t.Parallel()
		c := newCave(t)
		c.fight(t)
		c.steed(t)
		c.fixThatWaits(t, "Ogro")
		c.mustMount(t, c.caio, "Toren", "Ogro")
		c.toTheRoundsLastTurn(t)
		c.orderGoesBack(t, c.masterEnds(t))
	})
}

// The NPCs are down, so that a player's own end is the one that begins the round.
func TestUndoTurnOrder_ThePlayersOwnEnd(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.execSQL(t, `UPDATE combatants SET defeated = true WHERE label IN ('Goblin', 'Capitão Goblin')`)
	a.turnTo(t, 2, "Pensantus")
	a.fixThatWaits(t, "Toren")
	a.orderGoesBack(t, func() { a.mustEndTurn(t, a.ana, a.get(t, a.master)) })
}

// The last turn of the round is held by a save: the answer passes it.
func TestUndoTurnOrder_TheLastSaveAtTheEnd(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Goblin")
	e := a.get(t, a.master)
	a.mustAddEffect(t, e, holdPerson, []string{"Capitão Goblin"}, a.rounds(t, 10, "Capitão Goblin"))
	a.turnTo(t, 2, "Capitão Goblin")
	a.fixThatWaits(t, "Toren")
	a.mustEndTurnRaw(t, e)
	if n := a.openSaves(t); n != 1 {
		t.Fatalf("saves waiting = %d, want the turn held by one", n)
	}
	a.orderGoesBack(t, func() { a.mustSave(t, a.master, e, effectSaveFace(20)) })
}

// passes are the two ways a window that nobody uses is answered: its player's "Deixar passar" and the server's clock.
func (a *armed) passes(t *testing.T, u *user, kind playv1.ReactionKind) map[string]func() {
	t.Helper()
	return map[string]func(){
		"its player passes": func() { a.mustAnswer(t, u, a.get(t, a.master), a.windowOf(t, u, kind).GetId(), passAnswer) },
		"the server's clock passes": func() {
			g := &passGate{s: a.h.svc, campaignID: a.campaignID, since: a.h.svc.now()}
			a.h.clock.advance(5 * time.Minute)
			if err := g.passOver(t.Context()); err != nil {
				t.Fatalf("passOver() error = %v", err)
			}
		},
	}
}

// lastHeldBySave ends the round's last turn, the captain's, with a correction that waits and a save that holds it.
func (a *armed) lastHeldBySave(t *testing.T) *playv1.Encounter {
	t.Helper()
	e := a.get(t, a.master)
	a.mustAddEffect(t, e, holdPerson, []string{"Capitão Goblin"}, a.rounds(t, 10, "Capitão Goblin"))
	a.turnTo(t, 2, "Capitão Goblin")
	a.fixThatWaits(t, "Toren")
	a.mustEndTurnRaw(t, a.get(t, a.master))
	if n := a.openSaves(t); n != 1 {
		t.Fatalf("saves waiting = %d, want the turn held by one", n)
	}
	return e
}

// A readied action fired while the save waits holds the turn after it: the pass of its window is what ends the turn.
func TestUndoTurnOrder_TheReadiedWindowAfterTheSave(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"its player passes", "the server's clock passes"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			a := totals(t)
			a.turnTo(t, 2, "Toren")
			a.mustReady(t, a.caio, a.readyAttack(t, a.get(t, a.master)))
			a.turnTo(t, 2, "Goblin")
			e := a.lastHeldBySave(t)
			a.mustFire(t, e, "Toren")
			a.mustSave(t, a.master, e, effectSaveFace(20))
			a.orderGoesBack(t, a.passes(t, a.caio, kindReadied)[how])
		})
	}
}

// A readied move used after the save opens a feature's window, which holds the turn once more.
func TestUndoTurnOrder_TheFeatureWindowAfterTheSave(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"its player passes", "the server's clock passes"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			m := haloTable(t, whenItMoves)
			m.fightHalo(t)
			m.put(t, "Goblin", 12, 5)
			m.turnTo(t, 1, "Goblin,Capitão Goblin")
			ready := m.readyMoveRequest(t, m.get(t, m.master))
			ready.CombatantId = m.id(t, "Goblin")
			m.mustReady(t, m.master, ready)
			m.toTheRoundsLastTurn(t)
			m.fixThatWaits(t, "Toren")
			m.mustAddEffect(t, m.get(t, m.master), holdPerson, []string{"Capitão Goblin"}, m.rounds(t, 10, "Capitão Goblin"))
			m.mustEndTurnRaw(t, m.get(t, m.master))
			m.mustFire(t, m.get(t, m.master), "Goblin")
			m.mustSave(t, m.master, m.get(t, m.master), effectSaveFace(20))
			if _, err := m.frozenMove(t, m.master, "Goblin", 7, 5, func(r *playv1.MoveCombatantRequest) { r.ReleaseReadied = true }); err != nil {
				t.Fatalf("the readied move: %v", err)
			}
			m.orderGoesBack(t, m.passes(t, m.ana, kindFeature)[how])
		})
	}
}

// The damage of an enemy's area on a character is only rolled, names no attacker, and is not applied while a window is open
// (reactionGate): it opens no Hellish Rebuke (rebukeOwed), so none ever holds the turn that ended.
func TestUndoTurnOrder_AnAreasDamageOpensNoRebuke(t *testing.T) {
	t.Parallel()
	c := newCaveFrom(t, func(a *armed) {
		a.toren = a.caio.caster(t, a.campaignID, "Toren", "class:druid", "race:human", 5, abilities(12, 12, 14, 16, 10), nil, nil, nil, []string{flamingSphereKey})
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1, abilities(10, 14, 12, 10, 10), nil, []string{fireBolt})
		a.bri = a.bia.hero(t, a.campaignID, "Brisa", "class:fighter", "race:tiefling", 3, abilities(10, 12, 14, 10, 14), []string{rapier}, nil)
	})
	c.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: c.goblin.GetId()}}, npcRolls: []int{15},
		players: map[string]int32{"Toren": 20, "Pensantus": 12, "Brisa": 1}, reveal: []string{"Goblin"},
		at: map[string][2]int32{"Toren": {5, 7}, "Pensantus": {12, 7}, "Brisa": {9, 7}, "Goblin": {20, 7}},
	})
	c.execSQL(t, `UPDATE combatants SET side = 'enemy' WHERE label = 'Toren'`)
	c.castSphere(t, 2, 9, 8)
	c.turnTo(t, 1, "Brisa")
	e := c.get(t, c.master)
	c.mustAddEffect(t, e, holdPerson, []string{"Brisa"}, c.rounds(t, 10, "Brisa"))
	c.mustEndTurnRaw(t, e)
	c.h.roller.queue(2, 3)
	area := slices.IndexFunc(c.windows(t, c.bia), func(w *playv1.ReactionWindow) bool { return w.GetEffectSave().GetZoneId() != "" })
	if _, err := c.rollEffectSave(t, c.bia, e, c.windows(t, c.bia)[area].GetId(), effectSaveFace(1)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	var burn string
	if err := c.h.pool.QueryRow(t.Context(), `SELECT id::TEXT FROM pending_damages WHERE target_id = $1 AND status = 'rolled'`, c.id(t, "Brisa")).Scan(&burn); err != nil {
		t.Fatalf("read the area's damage: %v", err)
	}
	_, err := c.settle(t, c.master, e, burn, true)
	wantBlockedBy(t, "the damage while the other save waits", err, blockedReactionPending)
	c.mustSave(t, c.bia, e, effectSaveFace(20))
	if now := c.get(t, c.master); now.GetRound() != 2 || group(now) != "Toren" {
		t.Fatalf("round %d, on turn %q, want Toren in round 2", now.GetRound(), group(now))
	}
	hp := c.vitals(t, c.bri).GetHitPointsCurrent()
	if _, err := c.settle(t, c.master, e, burn, true); err != nil {
		t.Fatalf("ApplyPendingDamage() error = %v", err)
	}
	if got := c.vitals(t, c.bri).GetHitPointsCurrent(); got >= hp || got == 0 {
		t.Fatalf("Brisa's hit points = %d after %d: the case is not the one under test", got, hp)
	}
	if ws := c.windows(t, c.master); len(ws) != 0 {
		t.Errorf("windows after the area's damage = %v, want none", ws)
	}
}

// An area's save answered after the end passes the turn by itself, and the answer is no step of its own: the order
// goes back with the end that asked it.
func TestUndoTurnOrder_AnAreasAnswerGoesBackWithTheEnd(t *testing.T) {
	t.Parallel()
	c := sphereCave(t)
	c.zoneFight(t)
	c.castSphere(t, 2, 4, 8)
	e := c.get(t, c.master)
	order := labels(e)
	c.execSQL(t, `UPDATE combatants SET defeated = true WHERE encounter_id = $1 AND label = ANY($2)`, e.GetId(), order[slices.Index(order, current(e))+1:])
	c.fixThatWaits(t, order[0])
	w := newUndoWatch(t, c.armed)
	before, next := w.picture(t), c.nextRounds(t)
	end := func() {
		c.mustEndTurnRaw(t, c.get(t, c.master))
		c.h.roller.queue(2, 3)
		if _, err := c.rollEffectSave(t, c.caio, c.get(t, c.master), c.windowOf(t, c.caio, kindEffectSave).GetId(), effectSaveFace(20)); err != nil {
			t.Fatalf("RollEffectSave() error = %v", err)
		}
		if got := c.get(t, c.master).GetRound(); got != e.GetRound()+1 {
			t.Fatalf("round = %d, want %d: the case is not the one under test", got, e.GetRound()+1)
		}
	}
	end()
	c.undoLast(t)
	// The answered question stays as the record of its answer.
	rest := slices.DeleteFunc(difference(before, w.picture(t)), func(l string) bool { return strings.HasPrefix(l, "+ db/reaction_windows[") })
	if len(rest) != 0 {
		t.Errorf("after the undo the picture differs: %v", rest)
	}
	if got := c.nextRounds(t); got != next {
		t.Errorf("the next round after the undo = %q, want %q", got, next)
	}
}

// ordersKept counts the ends of a turn that keep an order to go back to.
const ordersKept = `SELECT count(*) FROM session_events WHERE kind IN ('turn_ended', 'turn_part_ended') AND payload->'turn' ? 'order'`

func TestUndoTurnOrder_AnEndWithNothingToGiveBackKeepsNoOrder(t *testing.T) {
	t.Parallel()
	t.Run("the round changes and nothing waits", func(t *testing.T) {
		t.Parallel()
		a := totals(t)
		a.turnTo(t, 3, "Toren")
		if n := a.countOf(t, ordersKept); n != 0 {
			t.Errorf("%d ends keep an order, want none", n)
		}
	})
	t.Run("a correction waits and the round goes on", func(t *testing.T) {
		t.Parallel()
		a := totals(t)
		a.turnTo(t, 2, "Pensantus")
		a.fix(t, "Goblin", 19)
		a.pass(t)
		if n := a.countOf(t, ordersKept); n != 0 {
			t.Errorf("%d ends keep an order, want none", n)
		}
	})
}

// The undo takes the correction made after the end first, then the end; the one made before it is next.
func TestUndoTurnOrder_CorrectionsBeforeAndAfterTheEnd(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Capitão Goblin")
	w := newUndoWatch(t, a)
	a.fix(t, "Toren", 3)
	before, next := w.picture(t), a.nextRounds(t)
	a.mustEndTurn(t, a.master, a.get(t, a.master))
	a.fixThatWaits(t, "Goblin")
	a.undoLast(t, a.get(t, a.master))
	if g := byLabel(t, a.get(t, a.master), "Goblin"); g.InitiativeNext != nil {
		t.Errorf("the Goblin = %v after the first undo, want nothing waiting", g)
	}
	a.undoLast(t, a.get(t, a.master))
	if rest := difference(before, w.picture(t)); len(rest) != 0 {
		t.Errorf("after the two undos the picture differs: %v", rest)
	}
	if got := a.nextRounds(t); got != next {
		t.Errorf("the next round = %q, want %q", got, next)
	}
	a.undoLast(t, a.get(t, a.master))
	if got := a.nextRoundOf(t, a.master); got != "" {
		t.Errorf("the next round after the earlier correction is taken back = %q, want none", got)
	}
}

func TestUndoTurnOrder_NoPlayerReadsTheTotalThatWaitsForAnNPC(t *testing.T) {
	t.Parallel()
	a := totals(t)
	a.turnTo(t, 2, "Goblin")
	a.fix(t, "Capitão Goblin", 30)
	a.turnTo(t, 2, "Capitão Goblin")
	players := []*user{a.caio, a.ana, a.bia}
	var next []string
	for _, u := range players {
		next = append(next, a.nextRoundOf(t, u))
	}
	theEndGoesBack(t, a, a.get(t, a.master), newUndoWatch(t, a))
	for i, u := range players {
		if g := byLabel(t, a.get(t, u), "Capitão Goblin"); g.InitiativeNext != nil || g.Initiative != nil {
			t.Errorf("a player reads the captain's totals: %v", g)
		}
		if got := a.nextRoundOf(t, u); got != next[i] {
			t.Errorf("a player reads the next round %q, want %q", got, next[i])
		}
		if lines := a.correctionLines(t, u); len(lines) != 0 {
			t.Errorf("a player reads the correction: %v", lines)
		}
	}
}
