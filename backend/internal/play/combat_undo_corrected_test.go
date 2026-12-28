package play

import (
	"encoding/json"
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/latejoin"
)

// An undo that writes back whole something of a character's state is refused after an "Ajustar" of a character the
// action names.

// rewriteEvent stores the event of the action as edit leaves it.
func rewriteEvent(t *testing.T, a *armed, id string, edit func(*actionEvent)) {
	t.Helper()
	var raw []byte
	if err := a.h.pool.QueryRow(t.Context(), `SELECT payload FROM session_events WHERE id = $1`, id).Scan(&raw); err != nil {
		t.Fatalf("read the event: %v", err)
	}
	ev, err := readEvent(raw)
	if err != nil {
		t.Fatalf("decode the event: %v", err)
	}
	edit(&ev)
	body, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("encode the event: %v", err)
	}
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE session_events SET payload = $2 WHERE id = $1`, id, string(body)); err != nil {
		t.Fatalf("write the event: %v", err)
	}
}

// wantRefused requires that the undo of the action is refused naming the combatant, and that it stays the one to undo.
func (a *armed) wantRefused(t *testing.T, e *playv1.Encounter, last, label string) {
	t.Helper()
	err := a.undo(t, a.master, e, last)
	if err == nil {
		t.Fatalf("UndoLastAction() went through, want it refused")
	}
	b := blockedOf(t, err)
	if b.GetReason() != playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED || !slices.Equal(b.GetCombatantIds(), []string{a.id(t, label)}) {
		t.Errorf("refusal = %v %v, want UNDO_TARGET_CHANGED naming %s", b.GetReason(), b.GetCombatantIds(), label)
	}
	if got := a.log(t, a.master, e).GetUndoableEventId(); got != last {
		t.Errorf("undoable event = %q after the refused undo, want %q", got, last)
	}
}

// damageWith is the applied damage on Toren, its event without hit points to compare and rewritten by edit.
func damageWith(t *testing.T, edit func(ev *actionEvent, toren string)) (*armed, *playv1.Encounter, string) {
	t.Helper()
	a := newArmed(t)
	e, last := appliedDamageOnToren(t, a)
	toren := a.id(t, "Toren")
	rewriteEvent(t, a, last, func(ev *actionEvent) {
		ev.Holds, ev.DeathBefore, ev.Hits, ev.Settled = nil, nil, nil, nil
		edit(ev, toren)
	})
	return a, e, last
}

func TestUndoIsRefusedAfterACorrectionOfWhatItWritesBackWhole(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		hp   int32 // what the correction sets
		edit func(ev *actionEvent, toren string)
	}{
		"temporary hit points the ended effects took off": {3, func(ev *actionEvent, id string) { ev.TempCleared = []tempCleared{{Combatant: id, Temp: 3}} }},
		"those of a second creature":                      {3, func(ev *actionEvent, id string) { ev.TempBeforeSecond = []tempCleared{{Combatant: id, Temp: 3}} }},
		"the hit of a feature's answer":                   {3, func(ev *actionEvent, id string) { ev.Rider = &riderEvent{Hit: &castHit{Target: id}} }},
		"the uses of a late roll":                         {3, func(ev *actionEvent, id string) { ev.Actor, ev.LateRoll = id, &latejoin.Roll{} }},
		"table states":                                    {3, func(ev *actionEvent, id string) { ev.Actor, ev.StatesChanged = id, true }},
		"the conditions of a change":                      {3, func(ev *actionEvent, id string) { ev.Actor, ev.CondSet = id, true }},
		"the conditions of a cast":                        {3, func(ev *actionEvent, id string) { ev.Hits = []castHit{{Target: id, CondSet: true}} }},
		"the conditions of Lay on Hands":                  {3, func(ev *actionEvent, id string) { ev.Target, ev.Res = id, &resourceEvent{CondSet: true} }},
		"the conditions of a trap": {3, func(ev *actionEvent, id string) {
			ev.Trap = &trapFireEvent{Caught: []trapCaughtEvent{{Target: id, CondSet: true}}}
		}},
		"the conditions in an answer's roll": {3, func(ev *actionEvent, id string) { ev.Rolls = []actionEvent{{Actor: id, CondSet: true}} }},
		"death saves":                        {3, func(ev *actionEvent, id string) { ev.Target, ev.DeathBefore = id, &deathState{} }},
		"death saves of a cast":              {3, func(ev *actionEvent, id string) { ev.Hits = []castHit{{Target: id, DeathBefore: &deathState{}}} }},
		"death saves of a roll":              {3, func(ev *actionEvent, id string) { ev.Settled = []damageHit{{Target: id, DeathBefore: &deathState{}}} }},
		"a concentration of the actor":       {0, func(ev *actionEvent, id string) { ev.Actor, ev.ConcEnded = id, huntersMark }},
		"a concentration the action ended": {0, func(ev *actionEvent, id string) {
			ev.EndedConcentrations = []endedConcentration{{Combatant: id, Spell: huntersMark}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e, last := damageWith(t, tt.edit)
			a.correct(t, a.toren, hpIs(tt.hp))
			a.wantRefused(t, e, last, "Toren")
		})
	}
}

func TestACorrectionOfAnotherCharacterRefusesNothing(t *testing.T) {
	t.Parallel()
	a, e, last := damageWith(t, func(ev *actionEvent, id string) { ev.TempCleared = []tempCleared{{Combatant: id, Temp: 3}} })
	a.correct(t, a.pens, hpIs(3))
	a.wantUndone(t, e, last)
}

// An attack writes nothing of the attacker back, so a correction of his hit points leaves its undo.
func TestACorrectionOfTheAttackerLeavesTheUndoOfHisAttack(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	e := a.threeAndAGoblin(t)
	a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
	last := lastUndoable(t, a)
	a.correct(t, a.toren, hpIs(3))
	a.wantUndone(t, e, last)
}

// With no "Ajustar" since, a concentration comes back to a character at 0 hit points as it always did: an event
// that kept no hit points, of a spell that waited and then went on.
func TestUndoWithNoCorrectionGivesAConcentrationToACharacterAtZero(t *testing.T) {
	t.Parallel()
	a, e, last := damageWith(t, func(ev *actionEvent, id string) {
		ev.HPKept, ev.EndedConcentrations = false, []endedConcentration{{Combatant: id, Spell: huntersMark}}
	})
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE character_vitals SET hit_points_current = 0 WHERE character_id = $1`, a.toren.GetId()); err != nil {
		t.Fatalf("change the hit points: %v", err)
	}
	a.wantUndone(t, e, last)
	if got := a.concentrationAs(t, a.master, "Toren"); got != huntersMark {
		t.Errorf("Toren concentrates on %q after the undo, want %q", got, huntersMark)
	}
}

func TestACorrectionOfTheSlotsLeavesTheUndoOfAConcentrationCast(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.concentrate(t, "Pensantus", webSpell)
	a.h.roller.queue(20) // the Goblin saves: the new spell has no effect to end
	a.mustCast(t, a.ana, e, "Pensantus", holdPerson, slotOfLevel(2), a.at(t, "Goblin"), noCastRoll)
	last := lastUndoable(t, a)
	a.correct(t, a.pens, func(r *playv1.AdjustCharacterVitalsRequest) {
		r.SpellSlotsUsed = []*playv1.SpellSlotsUsed{{Level: 2, Used: 2}}
	})
	a.wantUndone(t, e, last)
	if got := a.concentrationAs(t, a.master, "Pensantus"); got != webSpell {
		t.Errorf("Pensantus concentrates on %q after the undo, want %q", got, webSpell)
	}
}

// A cover mark belongs to the square: the undo of a move gives back the one of the square it goes back to.
func TestUndoOfAMoveAfterACoverMarkedGivesBackTheOldSquaresCover(t *testing.T) {
	t.Parallel()
	c := newCave(t)
	e := c.fight(t)
	c.mark(t, "Toren", playv1.CoverDegree_COVER_DEGREE_HALF)
	c.mustMove(t, c.caio, "Toren", 7, 7)
	last := lastUndoable(t, c.armed)
	c.mark(t, "Toren", playv1.CoverDegree_COVER_DEGREE_THREE_QUARTERS)
	c.wantUndone(t, e, last)
	if got := c.who(t, c.master, "Toren"); got.GetCoverMark() != playv1.CoverDegree_COVER_DEGREE_HALF || got.GetCol() != 6 {
		t.Errorf("after the undo Toren = cover %v on column %d, want half on column 6", got.GetCoverMark(), got.GetCol())
	}
}
