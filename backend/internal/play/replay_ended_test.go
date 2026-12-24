package play

import (
	"slices"
	"testing"
)

// A replayed action's event owns what the replay ended and the windows it made hold, for the undo of that action, and the
// answer's event keeps only what came before the replay.
func TestAReplayedActionsEventOwnsWhatTheReplayEnded(t *testing.T) {
	t.Parallel()
	end := func(c *combatTx) {
		c.endedEffects = slices.Grow(c.endedEffects, 1)[:len(c.endedEffects)+1]
		c.endedLines = slices.Grow(c.endedLines, 1)[:len(c.endedLines)+1]
		c.followUps = slices.Grow(c.followUps, 1)[:len(c.followUps)+1]
		c.followUpLines = slices.Grow(c.followUpLines, 1)[:len(c.followUpLines)+1]
		c.tempCleared = slices.Grow(c.tempCleared, 1)[:len(c.tempCleared)+1]
		c.endedConcentrations = slices.Grow(c.endedConcentrations, 1)[:len(c.endedConcentrations)+1]
		c.endedZones = slices.Grow(c.endedZones, 1)[:len(c.endedZones)+1]
		c.fell = slices.Grow(c.fell, 1)[:len(c.fell)+1]
		c.endedHolds = slices.Grow(c.endedHolds, 1)[:len(c.endedHolds)+1]
		c.madeHold = slices.Grow(c.madeHold, 1)[:len(c.madeHold)+1]
	}
	lengths := func(ev actionEvent) []int {
		return []int{
			len(ev.Restore), len(ev.EndedLines), len(ev.FollowUps), len(ev.FollowUpLines), len(ev.TempCleared),
			len(ev.EndedConcentrations), len(ev.EndedZones), len(ev.EndedHolds), len(ev.Fell), len(ev.MadeHold),
		}
	}
	all, none := []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}

	c := &combatTx{kind: eventSpellCast}
	end(c) // ended by the answer, before the replay
	before := c.endedMark()
	restore := c.setFellAside()
	end(c)
	replayed, ok := c.takeEnded(before, actionEvent{}).(actionEvent)
	restore()
	if !ok {
		t.Fatal("takeEnded() gave no action event")
	}
	if got := lengths(replayed); !slices.Equal(got, all) {
		t.Errorf("the replayed event holds %v, want %v", got, all)
	}
	c.kind = eventSpellCast
	answer, _ := withEndedEffects(c, actionEvent{}, 0).(actionEvent)
	if got := lengths(answer); !slices.Equal(got, all) {
		t.Errorf("the answer's event holds %v, want what came before the replay alone, %v", got, all)
	}

	quiet := &combatTx{kind: eventSpellCast}
	before = quiet.endedMark()
	restore = quiet.setFellAside()
	end(quiet)
	quiet.takeEnded(before, actionEvent{})
	restore()
	after, _ := withEndedEffects(quiet, actionEvent{}, 0).(actionEvent)
	if got := lengths(after); !slices.Equal(got, none) {
		t.Errorf("after a replay that ended something, the answer's event holds %v, want nothing", got)
	}
}

// A line written inside a replay names the falls of the replay alone: who fell before the replay stays on the answer's side,
// whether a line of the replay takes its falls or the replay leaves them for its event.
func TestAReplayedActionNamesItsOwnFallsAlone(t *testing.T) {
	t.Parallel()
	c := &combatTx{kind: eventTurnEnded, fell: []string{"answer"}} // a kind with no line: its causes take the falls
	before := c.endedMark()
	restore := c.setFellAside()
	c.fell = append(c.fell, "replay")
	line := c.takeFall(eventLastingAdded, actionEvent{})
	ev, ok := c.takeEnded(before, actionEvent{}).(actionEvent)
	restore()
	if !ok || !slices.Equal(line.Fell, []string{"replay"}) || len(ev.Fell) != 0 {
		t.Errorf("the line names %q and the event %q, want the replay's fall on the line alone", line.Fell, ev.Fell)
	}
	if !slices.Equal(c.fell, []string{"answer"}) {
		t.Errorf("the answer keeps %q, want its own fall", c.fell)
	}
}
