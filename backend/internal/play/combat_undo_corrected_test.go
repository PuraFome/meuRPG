package play

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	mapsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/maps/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// An undo is refused after an "Ajustar" of a character that an event going back names.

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

func TestUndoIsRefusedAfterACorrectionOfACharacterTheAttackNames(t *testing.T) {
	t.Parallel()
	for name, strike := range map[string]func(*testing.T, *armed, *playv1.Encounter){
		"the target of a hit": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustEndTurn(t, a.caio, e)
			a.mustEndTurn(t, a.ana, e)
			a.mustEndTurn(t, a.bia, e) // the goblin
			a.h.roller.queue(15)
			a.mustAttack(t, a.master, e, "Goblin", sword, "Toren", inAppRoll)
		},
		"the attacker": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			a.mustAttack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(15))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newArmed(t)
			e := a.threeAndAGoblin(t)
			strike(t, a, e)
			last := lastUndoable(t, a)
			a.correct(t, a.toren, hpIs(3))
			a.wantRefused(t, e, last, "Toren")
		})
	}
}

// A firing written in parts: Toren is named in the first, and the last one, the one to undo, does not name him.
func TestUndoIsRefusedForACharacterNamedOnlyInAnEventThatGoesBackWithTheAction(t *testing.T) {
	t.Parallel()
	r := newTrapRig(t)
	const goblins = 10
	r.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: r.goblins.GetId(), Count: goblins}},
		npcRolls: []int{2},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
	})
	p := r.trap(t, "Estátua", 15, 12, manyTrapEffect())
	ids := []string{r.id(t, "Toren")}
	for i := 1; i <= goblins; i++ {
		ids = append(ids, r.id(t, fmt.Sprintf("Goblin %d", i)))
	}
	if _, err := r.fireByHand(t, p, ids...); err != nil {
		t.Fatalf("FireTrap() error = %v", err)
	}
	e := r.get(t, r.master)
	last := r.log(t, r.master, e).GetUndoableEventId()
	if r.countOf(t, `SELECT count(*) FROM session_events WHERE id = $1 AND payload::text LIKE '%' || $2 || '%'`, last, ids[0]) != 0 {
		t.Fatal("the last part names Toren: the rest proves nothing")
	}
	damages := len(r.trapDamages(t))
	r.correct(t, r.toren, hpIs(3))
	r.wantRefused(t, e, last, "Toren")
	if got := r.point(t, r.master, p.GetId()).GetTrap().GetState(); got != mapsv1.TrapState_TRAP_STATE_TRIGGERED || len(r.trapDamages(t)) != damages {
		t.Errorf("after the refused undo the trap is %v with %d damages, want triggered with %d: nothing is written", got, len(r.trapDamages(t)), damages)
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
