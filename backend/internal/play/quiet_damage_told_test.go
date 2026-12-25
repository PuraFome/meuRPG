package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A damage that is the master's alone has the readers of the change by hand: who reads what it did. These tests need the
// database.

func TestAQuietDamageThatFellsAHiddenHolderTellsWhoReadsTheOneHeld(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ held, told string }{
		"a player held": {held: "Brisa", told: everyPlayer},
		"nobody held":   {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := markFight(t, true)
			a.moveTo(t, e, "Goblin", 5, 3)
			if tc.held != "" {
				a.holdsFast(t, "Goblin", tc.held)
			}
			a.felledByTheWaitingDamage(t, a.get(t, a.master), "Goblin", tc.told)
		})
	}
}

// felledByTheWaitingDamage has the master roll the damage that waits, which fells the creature, and checks who is told.
func (a *armed) felledByTheWaitingDamage(t *testing.T, e *playv1.Encounter, label, told string) {
	t.Helper()
	got := a.waitingOf(t, a.master, e, "Toren")
	if len(got) != 1 || got[0].GetAttackerId() != "" {
		t.Fatalf("the master's waiting damages = %v, want one with no attacker", got)
	}
	a.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, a.id(t, label))
	a.wantHints(t, 1, told, func() { a.mustDamage(t, a.master, e, got[0].GetId(), typedDamage(5)) })
	if _, _, fell := a.hp(t, label); !fell {
		t.Errorf("%s did not fall", label)
	}
}

// The same on a map with fog, where Pensantus's player alone sees the creature held.
func TestAQuietDamageOnAFogMapTellsWhoSeesTheOneHeld(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		held         bool
		hidden, told string
	}{
		"a creature one player sees": {held: true, told: "ana"},
		"a hidden creature held":     {held: true, hidden: "Refém"},
		"nobody held":                {},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCaveFrom(t, func(a *armed) { markHeroes(t, a, 5) })
			vigia := c.master.npc(t, c.campaignID, "Vigia", 100, 12)
			held := c.master.npc(t, c.campaignID, "Refém", 100, 12)
			f := newFogCaveWith(t, c)
			f.groupVision(t, false)
			e := f.start(t, plan{
				npcs:     []*playv1.Participant{{CharacterId: vigia.GetId()}, {CharacterId: held.GetId()}},
				npcRolls: []int{6, 1},
				players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 2},
				reveal:   []string{"Vigia", "Refém"},
				at:       map[string][2]int32{"Toren": {6, 7}, "Vigia": {7, 7}, "Refém": {8, 8}, "Pensantus": {5, 8}, "Brisa": {4, 7}},
			})
			f.markHit(t, f.caio, e, "Toren", "Vigia")
			f.torch(t, false)
			e = f.passTo(t, e, "Vigia")
			f.setHidden(t, e, "Vigia")
			f.walkVigia(t)
			if tc.held {
				f.holdsFast(t, "Vigia", "Refém")
			}
			if tc.hidden != "" {
				f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, tc.hidden))
			}
			f.felledByTheWaitingDamage(t, f.get(t, f.master), "Vigia", tc.told)
		})
	}
}
