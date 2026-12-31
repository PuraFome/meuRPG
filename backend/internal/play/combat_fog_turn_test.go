package play

import (
	"strings"
	"testing"
)

// The end of a turn is told to everybody, on a map with the fog too: every player reads the turn pass, so it counts in the
// revision of every player, and so does the undo that takes it back. The log still says nothing of the NPC whose turn ended.

// endTurnsUntil passes turns until the NPC of the label is on turn.
func (f *fogCave) endTurnsUntil(t *testing.T, label string) {
	t.Helper()
	for range 8 {
		e := f.get(t, f.master)
		if byID(e, e.GetCurrentCombatantId()).GetLabel() == label {
			return
		}
		f.mustEndTurn(t, f.master, e)
	}
	t.Fatalf("the turn of %s never came", label)
}

// turnReading is what a player reads of the combat: its revision and how often the log names a creature.
type turnReading struct {
	revision int32
	named    int
}

func (f *fogCave) turnReadings(t *testing.T, label string) map[string]turnReading {
	t.Helper()
	out := map[string]turnReading{}
	for name, u := range map[string]*user{"Toren's player": f.caio, "Pensantus's player": f.ana, "Brisa's player": f.bia} {
		out[name] = turnReading{revision: f.get(t, u).GetRevision(), named: strings.Count(f.logOf(t, u), label)}
	}
	return out
}

// wantTurnCounted requires that every player's revision went up by one and their log names the creature no more than before.
func wantTurnCounted(t *testing.T, what, label string, before, after map[string]turnReading) {
	t.Helper()
	for name, was := range before {
		if got := after[name].revision; got != was.revision+1 {
			t.Errorf("%s: revision went %d -> %d after %s, want %d", name, was.revision, got, what, was.revision+1)
		}
		if got := after[name].named; got > was.named {
			t.Errorf("%s: the log names %s %d times after %s, %d before", name, label, got, what, was.named)
		}
	}
}

func TestRN10_FogCombatTheEndOfAnUnseenTurnCountsForEveryPlayer(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, label string
		hidden      bool
	}{
		{"an NPC no player sees", "Ogro", false},
		{"a hidden NPC", "Goblin 1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := newFogCave(t)
			f.fightInSeparateTurns(t)
			if tc.hidden {
				f.hide(t, tc.label)
			}
			f.endTurnsUntil(t, tc.label)
			for _, u := range []*user{f.caio, f.ana, f.bia} {
				f.noLeak(t, "the combat before the end", f.copyOf(t, u), tc.label)
			}

			before := f.turnReadings(t, tc.label)
			f.mustEndTurn(t, f.master, f.get(t, f.master))
			ended := f.turnReadings(t, tc.label)
			wantTurnCounted(t, "the end of the turn", tc.label, before, ended)

			f.undoLast(t)
			wantTurnCounted(t, "the undo of the end", tc.label, ended, f.turnReadings(t, tc.label))
		})
	}
}
