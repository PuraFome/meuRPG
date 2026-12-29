package leaktest

import (
	"slices"
	"strings"
	"testing"
	"time"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master takes a creature it keeps hidden out of a running fight (#1662, RN-10): no player gets a line of it.
func TestAHiddenCreatureTheMasterRemovesGivesAPlayerNoLine(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, true)
	var hidden string
	for _, c := range w.encounterOf(w.master).GetCombatants() {
		if c.GetHidden() {
			hidden = c.GetId()
		}
	}
	before := plain(t, w.logOf(w.ana))
	must(w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: hidden, IdempotencyKey: newKey(),
	})))
	if after := plain(t, w.logOf(w.ana)); after != before {
		t.Errorf("Ana reads after the removal:\n%s\nwant what she read before:\n%s", after, before)
	}
}

// The earlier lines of a creature of the master that he takes out leave the players' log, as before (#1662, RN-10): only the
// lines of a player's character keep their name.
func TestTheEarlierLinesOfACreatureTheMasterRemovesLeaveAPlayersLog(t *testing.T) {
	t.Parallel()
	w := newLateJoinWorld(t, false)
	var id string
	for _, c := range w.encounterOf(w.ana).GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC {
			id = c.GetId()
		}
	}
	must(w.master.combat.SetCombatantConditions(t.Context(), rq(&playv1.SetCombatantConditionsRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(), Conditions: &playv1.ConditionList{Keys: []string{"condition:prone"}},
	})))
	names := func() (n int) {
		for _, l := range w.logOfPerson(w.ana) {
			if l.GetActorId() == id || l.GetTargetId() == id {
				n++
			}
		}
		return n
	}
	if names() == 0 {
		t.Fatal("Ana reads no line of the creature: the row checks nothing")
	}
	must(w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: id, IdempotencyKey: newKey(),
	})))
	if n := names(); n != 0 {
		t.Errorf("Ana still reads %d lines of the creature", n)
	}
}

// heardAfter opens the two players' streams, runs write and ends the session: the kinds of event each of them got for the write.
func (w *lateJoinWorld) heardAfter(t *testing.T, write func()) (ana, caio string) {
	t.Helper()
	w.hints.Settle(t)
	watchers := []*streamWatcher{w.watchStream(w.ana), w.watchStream(w.caio)}
	write()
	must(w.master.play.EndGameSession(t.Context(), rq(&playv1.EndGameSessionRequest{CampaignId: w.campaign, GameSessionId: w.session})))
	heard := make([]string, len(watchers))
	for i, sw := range watchers {
		select {
		case <-sw.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("%s's stream did not end with the session", sw.p.name)
		}
		heard[i] = strings.TrimSuffix(gameHints(sw.since(1)), " session_ended")
	}
	return heard[0], heard[1]
}

func (w *lateJoinWorld) remove(t *testing.T, combatantID string) {
	t.Helper()
	must(w.master.combat.RemoveCombatant(t.Context(), rq(&playv1.RemoveCombatantRequest{
		CampaignId: w.campaign, EncounterId: w.encounter.GetId(), CombatantId: combatantID, IdempotencyKey: newKey(),
	})))
}

// The map is read again when a character left, and only then. A creature the master keeps hidden, or one out of the players'
// sight in the fog of war, leaves their reads and the table screen's as they were; the hints are the same for both players.
func TestTheMapIsReadAgainWhenACharacterLeft(t *testing.T) {
	t.Parallel()
	const changed, logged = "encounter_changed", "encounter_changed combat_log_changed"
	for _, tc := range []struct {
		name   string
		hidden bool // the world has the creature the master hides
		pick   func(t *testing.T, w *lateJoinWorld) string
		unread bool // no player has the leaver: every read stays
		want   string
	}{
		{name: "a creature the master hides", hidden: true, unread: true, want: changed, pick: func(t *testing.T, w *lateJoinWorld) string {
			i := slices.IndexFunc(w.encounterOf(w.master).GetCombatants(), (*playv1.Combatant).GetHidden)
			return w.encounterOf(w.master).GetCombatants()[i].GetId()
		}},
		{name: "a creature out of sight in the fog of war", unread: true, want: changed, pick: func(t *testing.T, w *lateJoinWorld) string {
			id := w.npcIn(t)
			w.placeForced(w.master, w.encounter.GetId(), placement{id, 15, 2})
			if w.sees(w.ana, id) || w.sees(w.caio, id) {
				t.Fatal("a player sees the creature: the row checks nothing")
			}
			return id
		}},
		{name: "a creature they see", want: logged, pick: func(t *testing.T, w *lateJoinWorld) string {
			id := w.npcIn(t)
			if !w.sees(w.ana, id) {
				t.Fatal("Ana does not see the creature: the row checks nothing")
			}
			return id
		}},
		{name: "a player's character", want: logged + " map_changed", pick: func(t *testing.T, w *lateJoinWorld) string { return w.comeIn(t) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := newLateJoinWorld(t, tc.hidden)
			id := tc.pick(t, w)
			reads := func() map[string]string {
				return map[string]string{
					"Ana's combat": plain(t, w.encounterOf(w.ana)), "Ana's log": plain(t, w.logOf(w.ana)),
					"Caio's combat": plain(t, w.encounterOf(w.caio)), "Caio's log": plain(t, w.logOf(w.caio)),
					"the table screen": plain(t, w.readScreen(t, tc.name, w.tvReader(), nil)),
				}
			}
			before := reads()
			var after map[string]string
			ana, caio := w.heardAfter(t, func() {
				w.remove(t, id)
				after = reads()
			})
			if ana != tc.want || caio != tc.want {
				t.Errorf("Ana heard %q and Caio %q, want %q", ana, caio, tc.want)
			}
			for who, was := range before {
				if tc.unread && after[who] != was {
					t.Errorf("%s reads after the removal:\n%s\nwant what was read before:\n%s", who, after[who], was)
				}
			}
		})
	}
}

// npcIn is a creature of the master that the players are not told is hidden.
func (w *lateJoinWorld) npcIn(t *testing.T) string {
	t.Helper()
	for _, c := range w.encounterOf(w.ana).GetCombatants() {
		if c.GetKind() == playv1.CombatantKind_COMBATANT_KIND_NPC {
			return c.GetId()
		}
	}
	t.Fatal("no creature of the master in Ana's combat")
	return ""
}
