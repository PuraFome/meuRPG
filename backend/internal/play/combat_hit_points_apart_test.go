package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Each correction of the master on a character stands apart: what it opens and ends is its own, for the undo to take
// back that and nothing of another.

// concentrationSaves are the ids of the concentration saves that are open.
func (a *armed) concentrationSaves(t *testing.T) (ids []string) {
	t.Helper()
	for _, w := range a.windows(t, a.master) {
		if w.GetKind() == playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE {
			ids = append(ids, w.GetId())
		}
	}
	return ids
}

func TestUndoOfTheSecondDamageLeavesTheFirstSaveToAnswer(t *testing.T) {
	t.Parallel()
	a := concentratingPensantus(t)
	a.hand(t, "Pensantus", damageHP(2))
	first := a.concentrationSaves(t)
	a.hand(t, "Pensantus", damageHP(2))
	if both := a.concentrationSaves(t); len(first) != 1 || len(both) != 2 {
		t.Fatalf("the saves = %v then %v, want one then two", first, both)
	}
	e := a.get(t, a.master)
	a.mustUndo(t, e)
	if left := a.concentrationSaves(t); !slices.Equal(left, first) {
		t.Fatalf("the saves after the undo = %v, want the first %v", left, first)
	}
	if err := a.concentrationSaveFor(t, a.ana, e, first[0], func(r *playv1.ResolveConcentrationSaveRequest) {
		r.Roll = &playv1.ResolveConcentrationSaveRequest_D20Face{D20Face: 1}
	}); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	if got := a.concentratingOn(t, "Pensantus"); got != "" {
		t.Errorf("Pensantus concentrates on %q after a failed save, want nothing", got)
	}
}

func TestUndoOfTheSecondLossGivesBackTheSecondConcentrationAlone(t *testing.T) {
	t.Parallel()
	for name, fall := range map[string]func(hp int32) func(*playv1.AdjustCombatantHitPointsRequest){
		"a damage":   damageHP,
		"an exact 0": func(int32) func(*playv1.AdjustCombatantHitPointsRequest) { return actionsRestSetHP(0) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := concentratingPensantus(t)
			a.hand(t, "Pensantus", fall(a.vitals(t, a.pens).GetHitPointsCurrent()))
			a.hand(t, "Pensantus", healHP(5))
			a.concentrate(t, "Pensantus", holdPerson)
			a.hand(t, "Pensantus", fall(5))
			a.mustUndo(t, a.get(t, a.master))
			if got := a.concentratingOn(t, "Pensantus"); got != holdPerson {
				t.Errorf("Pensantus concentrates on %q after the undo, want %q", got, holdPerson)
			}
			if got := a.vitals(t, a.pens).GetHitPointsCurrent(); got != 5 {
				t.Errorf("hit points after the undo = %d, want 5", got)
			}
			if first, second := concentrationEndedLines(t, a, webSpell), concentrationEndedLines(t, a, holdPerson); first != 1 || second != 0 {
				t.Errorf("concentration ended lines = %d and %d, want 1 and 0", first, second)
			}
		})
	}
}

func TestUndoOfAHealLeavesTheSaveOfTheDamageWaiting(t *testing.T) {
	t.Parallel()
	a := concentratingPensantus(t)
	a.hand(t, "Pensantus", damageHP(2))
	save := a.concentrationSaves(t)
	a.hand(t, "Pensantus", healHP(1))
	a.mustUndo(t, a.get(t, a.master))
	if left := a.concentrationSaves(t); len(save) != 1 || !slices.Equal(left, save) {
		t.Errorf("the saves after the undo of the heal = %v, want %v", left, save)
	}
}

// A combat in setup asks no concentration save (AskConcentrationSave refuses it too).
func TestADamageOfTheMasterInSetupOpensNoSave(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: a.goblin.GetId()}},
		npcRolls: []int{3},
		players:  map[string]int32{"Toren": 18, "Pensantus": 10, "Brisa": 1},
		setup:    true,
	})
	a.concentrate(t, "Pensantus", webSpell)
	a.hand(t, "Pensantus", damageHP(2))
	var saves int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM reaction_windows WHERE reactor_id = $1`, a.id(t, "Pensantus")).Scan(&saves); err != nil {
		t.Fatalf("count the windows: %v", err)
	}
	if saves != 0 {
		t.Errorf("windows opened in setup = %d, want none", saves)
	}
}
