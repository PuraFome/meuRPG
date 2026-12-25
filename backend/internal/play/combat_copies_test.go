package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The labels of the copies of a creature (RN-19): the numbers the players read have no gap made by a copy they have never
// read, and a copy read once keeps its label.

// markHidden is the master hiding or showing the combatant with the label.
func (a *armed) markHidden(t *testing.T, label string, hidden bool) *playv1.Encounter {
	t.Helper()
	res, err := a.master.combat.SetCombatantHidden(t.Context(), connect.NewRequest(&playv1.SetCombatantHiddenRequest{
		CampaignId: a.campaignID, EncounterId: a.get(t, a.master).GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(), Hidden: hidden,
	}))
	if err != nil {
		t.Fatalf("SetCombatantHidden(%s, %v) error = %v", label, hidden, err)
	}
	return res.Msg.GetEncounter()
}

// wantCopies compares the labels of the copies of name that u reads, sorted.
func (a *armed) wantCopies(t *testing.T, u *user, when, name string, want ...string) {
	t.Helper()
	var got []string
	for _, c := range a.get(t, u).GetCombatants() {
		if l := c.GetLabel(); l == name || len(l) > len(name) && l[:len(name)+1] == name+" " {
			got = append(got, l)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("%s: copies of %s = %q, want %q", when, name, got, want)
	}
}

// unreadRows is how many copies of name no player has read.
func (a *armed) unreadRows(t *testing.T, name string) (n int) {
	t.Helper()
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM combatants WHERE unread_name = $1`, name).Scan(&n); err != nil {
		t.Fatalf("count the unread copies: %v", err)
	}
	return n
}

func TestCopiesShownAloneTakeTheNumbersReadInOrder(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.monsterSetup(t, false) // a combat in setup
	a.mustAddMonsters(t, e, nil)
	hidden := a.id(t, "Bandido 2")
	a.markHidden(t, "Bandido 2", false)
	a.wantCopies(t, a.master, "one shown", "Bandido", "Bandido", "Bandido 1", "Bandido 3")
	a.wantCopies(t, a.caio, "one shown", "Bandido", "Bandido")
	if a.id(t, "Bandido") != hidden || a.unreadRows(t, "Bandido") != 2 {
		t.Errorf("the shown copy changed, or %d rows are unread, want 2", a.unreadRows(t, "Bandido"))
	}
	// Read once, it keeps its label, hidden and shown again.
	a.markHidden(t, "Bandido", true)
	a.markHidden(t, "Bandido", false)
	a.wantCopies(t, a.caio, "shown again", "Bandido", "Bandido")
	// The next ones shown count on from the plain name, which is number 1: "Bandido 3" takes 2, and 1 moves only if taken.
	a.markHidden(t, "Bandido 3", false)
	a.wantCopies(t, a.caio, "two shown", "Bandido", "Bandido", "Bandido 2")
	a.wantCopies(t, a.master, "two shown", "Bandido", "Bandido", "Bandido 1", "Bandido 2")
}

func TestCopiesAShownNewcomerAndTheHiddenOneThatMoves(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.monsterSetup(t, false)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.Count = 2 })
	res := a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.Count = 1; r.Hidden = new(false) })
	if got := byLabelID(t, res.GetEncounter(), res.GetCombatantIds()[0]); got != "Bandido" {
		t.Errorf("the response names the newcomer %q, want Bandido", got)
	}
	a.wantCopies(t, a.caio, "a shown newcomer beside hidden ones", "Bandido", "Bandido")
	// "Bandido 1" shown is number 1 again: it takes "Bandido 2", whose hidden owner moves on.
	a.markHidden(t, "Bandido 1", false)
	a.wantCopies(t, a.caio, "the hidden one shown", "Bandido", "Bandido", "Bandido 2")
	a.wantCopies(t, a.master, "the hidden one shown", "Bandido", "Bandido", "Bandido 2", "Bandido 3")
}

func TestCopiesShownTogetherKeepTheirNumbersOrAreNumberedAsAGroup(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		hit  []string // the hidden copies the cast reveals together
		want []string
	}{
		{"three together", []string{"Goblin 1", "Goblin 2", "Goblin 3"}, []string{"Goblin 1", "Goblin 2", "Goblin 3"}},
		{"with a gap", []string{"Goblin 2", "Goblin 3"}, []string{"Goblin 1", "Goblin 2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newAreaCave(t)
			c.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: c.goblins.GetId(), Count: 3}, {CharacterId: c.capitao.GetId()}},
				npcRolls: []int{2, 2, 2, 2},
				players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
				reveal:   []string{"Capitão Goblin"},
				at: map[string][2]int32{
					"Pensantus": {12, 7}, "Toren": {21, 8}, "Brisa": {4, 7},
					"Goblin 1": {18, 7}, "Goblin 2": {22, 8}, "Goblin 3": {20, 3}, "Capitão Goblin": {12, 13},
				},
			})
			c.passTo(t, c.get(t, c.master), "Pensantus")
			if len(tc.hit) < 3 {
				c.execSQL(t, `UPDATE combatants SET grid_col = 2, grid_row = 2 WHERE id = $1`, c.id(t, "Goblin 1"))
			}
			c.setRules(t, func(r *campaignsv1.TableRules) {
				r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_REVEAL
			})
			w := newUndoWatch(t, c.armed)
			c.h.roller.queue(10, 10, 10, 10)
			w.run(t, "a cast that reveals copies", nil, func() {
				c.mustCastArea(t, c.ana, "Pensantus", fireball, slotOfLevel(3), at(20, 7), nil)
				c.wantCopies(t, c.ana, "the cast", "Goblin", tc.want...)
			})
			c.wantCopies(t, c.ana, "after the undo", "Goblin")
			c.wantCopies(t, c.master, "after the undo", "Goblin", "Goblin 1", "Goblin 2", "Goblin 3")
			if n := c.unreadRows(t, "Goblin"); n != 3 {
				t.Errorf("unread copies after the undo = %d, want 3", n)
			}
		})
	}
}

// A row written before the column is NULL: it counts as read and keeps its label.
func TestCopiesARowWithNoUnreadNameKeepsItsLabel(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.monsterSetup(t, false)
	a.mustAddMonsters(t, e, nil)
	a.execSQL(t, `UPDATE combatants SET unread_name = NULL WHERE label = 'Bandido 3'`)
	a.markHidden(t, "Bandido 3", false)
	a.wantCopies(t, a.caio, "an old row shown", "Bandido", "Bandido 3")
}

// A character that comes late with the name of a hidden copy takes the label, and the undo of the entry gives it back.
func TestCopiesUndoOfALateEntryGivesTheLabelBack(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.lateParty(t)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) { r.Count = 1; r.Name = "Brisa" })
	w := newUndoWatch(t, a)
	w.run(t, "a character comes into the fight", nil, func() {
		a.mustJoinLate(t, e, a.bri)
		a.wantCopies(t, a.master, "with her in", "Brisa", "Brisa", "Brisa 2")
	})
	a.wantCopies(t, a.master, "after the undo", "Brisa", "Brisa")
}

// The answer to a zone's save shows the creature, and the undo of the cast gives its label back with its hiding.
func TestCopiesUndoOfAZonesRevealGivesTheLabelBack(t *testing.T) {
	t.Parallel()
	c := greaseCave(t)
	c.hideVampire(t)
	// A second copy nobody read, hidden.
	c.execSQL(t, `UPDATE combatants SET label = 'Vampiro 2', unread_name = 'Vampiro' WHERE id = $1`, c.id(t, "Vampiro"))
	w := c.greaseOnVampire(t)
	if _, err := c.answerBoss(t, w, 1, false); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	c.wantCopies(t, c.ana, "after the answer", "Vampiro", "Vampiro")
	c.undoLast(t)
	c.wantCopies(t, c.master, "after the undo", "Vampiro", "Vampiro 2")
	if n := c.unreadRows(t, "Vampiro"); n != 1 {
		t.Errorf("unread copies after the undo = %d, want 1", n)
	}
}
