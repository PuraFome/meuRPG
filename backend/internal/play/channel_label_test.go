package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The line of a Channel Divinity names each creature by the label it has, and one that left the fight by the label it had.
// These tests need the database.

func TestTheChannelLineNamesEachCreatureByItsLabel(t *testing.T) {
	t.Parallel()
	zombies := map[string][2]int32{"Morto A": {4, 4}, "Morto B": {2, 3}}
	for name, tc := range map[string]struct {
		key          string
		zombies      map[string][2]int32
		renamed, was string // the creature numbered again, and one that leaves
		act          func(t *testing.T, a *armed) func(*playv1.TakeActionRequest)
	}{
		"Turn Undead": {
			key: turnUndead, zombies: zombies, renamed: "Morto A", was: "Morto B",
			act: func(*testing.T, *armed) func(*playv1.TakeActionRequest) { return nil },
		},
		"Preserve Life": {
			key: preserveLife, renamed: "Toren", was: "Goblin",
			act: func(t *testing.T, a *armed) func(*playv1.TakeActionRequest) {
				t.Helper()
				a.hurt(t, a.toren, 5)
				a.put(t, "Goblin", 3, 4)
				a.adjustForDC(t, a.get(t, a.master), "Goblin", newKey(), damageHP(6))
				return preserve(t, a, map[string]int32{"Toren": 5, "Goblin": 2})
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := channelTable(t, tc.zombies)
			edit := tc.act(t, a)
			a.h.roller.queue(3, 3)
			if _, err := a.takeActionRaw(t, a.bia, e, "Brisa", tc.key, edit); err != nil {
				t.Fatalf("TakeAction() error = %v", err)
			}
			a.execSQL(t, `UPDATE combatants SET label = 'Outro nome' WHERE id = $1`, a.id(t, tc.renamed))
			a.removeReactionCombatant(t, e, tc.was)
			got := a.channelNames(t, e)
			slices.Sort(got)
			want := []string{tc.was, "Outro nome"}
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("the master's line names %v, want %v", got, want)
			}
		})
	}
}

// channelNames are the labels the master's log names in the Channel Divinity results.
func (a *armed) channelNames(t *testing.T, e *playv1.Encounter) (out []string) {
	t.Helper()
	for _, l := range logEntries(a.log(t, a.master, e)) {
		for _, h := range l.GetChannelDivinity().GetHeals() {
			out = append(out, h.GetLabel())
		}
		for _, tn := range l.GetChannelDivinity().GetTurns() {
			out = append(out, tn.GetLabel())
		}
	}
	return out
}
