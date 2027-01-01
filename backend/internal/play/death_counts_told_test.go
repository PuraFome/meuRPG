package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The counts are numbers of the vitals (RN-03): whatever writes them tells the vitals again, and the last copy a stream
// hears of the character is the one that stands.

// wantToldCounts is wantToldCountsOf for Toren.
func wantToldCounts(t *testing.T, a *armed, step string, successes, failures int32, ws ...*watcher) {
	t.Helper()
	wantToldCountsOf(t, a, a.toren, step, successes, failures, ws...)
}

// wantToldCountsOf marks the streams and reads the newest vitals of c each of them heard since the last mark.
func wantToldCountsOf(t *testing.T, a *armed, c *charactersv1.Character, step string, successes, failures int32, ws ...*watcher) {
	t.Helper()
	a.master.markCurrentMap(t, a.campaignID, a.mapID, ws...)
	for i, w := range ws {
		var last *playv1.CharacterVitals
		for _, ev := range w.beforeMarker(t) {
			if v := ev.GetVitalsChanged().GetVitals(); v.GetCharacterId() == c.GetId() {
				last = v
			}
		}
		if last == nil {
			t.Errorf("%s: stream %d heard no vitals of %s", step, i, c.GetName())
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
	a.mustEndTurn(t, a.master, e) // the next save is of his next turn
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

// toldRoad is a road that tells a copy of a character's vitals read before its death save counts were written: do takes it.
type toldRoad struct {
	a                   *armed
	who                 *charactersv1.Character
	owner               *user
	do                  func()
	successes, failures int32
}

// blowRoad is a hit on Toren with hp hit points and temp temporary ones, extra past what kills outright.
func blowRoad(hp, temp, extra, failures int32) func(*testing.T) toldRoad {
	return func(t *testing.T) toldRoad {
		t.Helper()
		a, e, id, amount := massive(t, false, hp, temp, extra)
		return toldRoad{a: a, who: a.toren, owner: a.caio, failures: failures, do: func() { zeroHPApply(t, a, e, id, amount) }}
	}
}

func wordKillRoad(t *testing.T) toldRoad {
	t.Helper()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	return toldRoad{a: a, who: a.toren, owner: a.caio, failures: 3, do: func() {
		a.mustCast(t, a.ana, e, "Pensantus", wordKill, slotOfLevel(9), a.at(t, "Toren"), noCastRoll)
	}}
}

func exhaustionSixRoad(t *testing.T) toldRoad {
	t.Helper()
	a, e := keptStart(t)
	a.correct(t, a.toren, hpIs(0))
	return toldRoad{a: a, who: a.toren, owner: a.caio, failures: 3, do: func() {
		if _, err := a.setExhaustion(t, e, "Toren", 6, 0, false); err != nil {
			t.Fatalf("SetExhaustion(6) error = %v", err)
		}
	}}
}

// frenzyUndoRoad is the undo of a turn's end that took Brisa, at 0 hit points, to the sixth level of exhaustion: the
// correction leaves her rage, and the end without an attack ends it and its Frenzy.
func frenzyUndoRoad(t *testing.T) toldRoad {
	t.Helper()
	a, e := berserkerTable(t, 3, "subclass:berserker")
	exhaust(t, a, e, "Brisa", 5)
	e, err := a.rage(t, e, true)
	if err != nil {
		t.Fatalf("rage: %v", err)
	}
	a.correct(t, a.bri, hpIs(0))
	if _, err := a.endTurnRaw(t, a.master, e, false); err != nil {
		t.Fatalf("EndTurn() error = %v", err)
	}
	if got := a.vitals(t, a.bri); got.GetExhaustionLevel() != 6 || got.GetDeathFailures() != 3 {
		t.Fatalf("Brisa after the end = level %d, %d failures; want 6 and 3", got.GetExhaustionLevel(), got.GetDeathFailures())
	}
	return toldRoad{a: a, who: a.bri, owner: a.bia, do: func() { undoLast(t, a, e) }}
}

// The last copy told stands, so each of these roads puts the new counts on the copy it read before them.
func TestTheCopyOfTheVitalsToldLastCarriesTheCountsWrittenAfterIt(t *testing.T) {
	t.Parallel()
	for name, road := range map[string]func(*testing.T) toldRoad{
		"a blow that kills outright":                       blowRoad(5, 0, 0, 3),
		"temporary hit points take part of a blow at 0":    blowRoad(0, 5, -1, 1),
		"a spell that drops to 0 hit points with failures": wordKillRoad,
		"the sixth level of exhaustion at 0 hit points":    exhaustionSixRoad,
		"the undo of a turn's end that gave exhaustion":    frenzyUndoRoad,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := road(t)
			master, owner := r.a.master.watch(t, r.a.campaignID), r.owner.watch(t, r.a.campaignID)
			master.ready(t)
			owner.ready(t)
			r.do()
			wantToldCountsOf(t, r.a, r.who, name, r.successes, r.failures, master, owner)
		})
	}
}

// A death save is taken back after the sheet marked the character dead: there is nothing to tell of the dead.
func TestTheUndoOfADeathSaveStandsForACharacterMarkedDead(t *testing.T) {
	t.Parallel()
	a, e := keptStart(t)
	torenSaves(t, a, e, 5)
	a.markedDead(t, a.toren)
	undoLast(t, a, e)
	if got := byLabel(t, a.get(t, a.master), "Toren").GetDeathFailures(); got != 0 {
		t.Errorf("Toren's failures after the undo = %d, want 0", got)
	}
}
