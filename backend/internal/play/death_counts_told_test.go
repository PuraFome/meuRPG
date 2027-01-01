package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The counts are numbers of the vitals (RN-03): whatever writes them tells the vitals again, and the last copy a stream
// hears of the character is the one that stands.

// wantToldCounts marks the streams and reads the newest vitals of Toren each of them heard since the last mark.
func wantToldCounts(t *testing.T, a *armed, step string, successes, failures int32, ws ...*watcher) {
	t.Helper()
	a.master.markCurrentMap(t, a.campaignID, a.mapID, ws...)
	for i, w := range ws {
		var last *playv1.CharacterVitals
		for _, ev := range w.beforeMarker(t) {
			if v := ev.GetVitalsChanged().GetVitals(); v.GetCharacterId() == a.toren.GetId() {
				last = v
			}
		}
		if last == nil {
			t.Errorf("%s: stream %d heard no vitals of Toren", step, i)
		} else if last.GetDeathSuccesses() != successes || last.GetDeathFailures() != failures {
			t.Errorf("%s: stream %d heard %d successes and %d failures last, want %d and %d",
				step, i, last.GetDeathSuccesses(), last.GetDeathFailures(), successes, failures)
		}
	}
}

func wantSnapshotCounts(t *testing.T, a *armed, step string, successes, failures int32) {
	t.Helper()
	if v := a.vitals(t, a.toren); v.GetDeathSuccesses() != successes || v.GetDeathFailures() != failures {
		t.Errorf("%s: the session reads %d successes and %d failures, want %d and %d", step, v.GetDeathSuccesses(), v.GetDeathFailures(), successes, failures)
	}
}

// A death save, a damage at 0 hit points and their undo tell the counts as they are after, and they are still there once
// the fight ended.
func TestTheVitalsToldCarryTheDeathSaveCountsAsTheyStand(t *testing.T) {
	t.Parallel()
	a, e := keptStart(t)
	a.correct(t, a.toren, hpIs(1))
	bowBlow(t, a, e, 3)
	master, owner := a.master.watch(t, a.campaignID), a.caio.watch(t, a.campaignID)
	master.ready(t)
	owner.ready(t)
	torenSaves(t, a, e, 12)
	wantToldCounts(t, a, "a death save", 1, 0, master, owner)
	torenSaves(t, a, e, 5)
	wantToldCounts(t, a, "a failed save", 1, 1, master, owner)
	bowBlow(t, a, e, 3)
	wantToldCounts(t, a, "a damage at 0 hit points", 1, 2, master, owner)
	undoLast(t, a, e)
	wantToldCounts(t, a, "its undo", 1, 1, master, owner)
	a.endCombat(t, e)
	wantSnapshotCounts(t, a, "after the fight", 1, 1)
}

// Sparing the dying outside a fight makes three successes, and the table hears them.
func TestSparingOutsideAFightTellsTheCounts(t *testing.T) {
	t.Parallel()
	a, e := keptStart(t)
	torenSaves(t, a, e, 5)
	a.endCombat(t, e)
	wantSnapshotCounts(t, a, "after the fight", 0, 1)
	master, owner := a.master.watch(t, a.campaignID), a.caio.watch(t, a.campaignID)
	master.ready(t)
	owner.ready(t)
	a.mustCastOut(t, a.bia, a.bri, spareDying, nil, false, []*charactersv1.Character{a.toren})
	wantToldCounts(t, a, "sparing", 3, 0, master, owner)
	wantSnapshotCounts(t, a, "spared", 3, 0)
}
