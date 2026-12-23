package play

import (
	"slices"
	"strconv"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Web asks its save at the start of the turn, and a failure adds another effect (RN-22): the added one
// keeps the visibility and the audience of the web, so the player of who is caught reads it only when
// they read the web (RN-10).
func TestAnEffectAFailedSaveAddsKeepsTheVisibilityOfItsSource(t *testing.T) {
	t.Parallel()
	for _, visible := range []bool{false, true} {
		t.Run("visible "+strconv.FormatBool(visible), func(t *testing.T) {
			t.Parallel()
			checkAddedEffectReaders(t, visible)
		})
	}
}

// failedWebSave has Toren start his turn in a web and the master fail the save for him.
func failedWebSave(t *testing.T, visible bool) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCasters(t)
	e := a.closeFight(t)
	rounds := a.rounds(t, 10, "Pensantus")
	a.mustAddEffect(t, e, webSpell, []string{"Toren"}, func(r *playv1.AddLastingEffectRequest) {
		rounds(r)
		r.PlayerVisible = &visible
	})
	const kind = playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE
	for range 8 { // the turns pass until Toren's starts and his save is asked
		if a.windowOf(t, a.master, kind) != nil {
			break
		}
		if _, err := a.endTurnRaw(t, a.master, e, true); err != nil {
			t.Fatalf("EndTurn() error = %v", err)
		}
	}
	w := a.windowOf(t, a.master, kind)
	if w == nil {
		t.Fatal("Toren's save of the web is not asked")
	}
	if _, err := a.rollEffectSave(t, a.master, e, w.GetId(), effectSaveFace(2)); err != nil {
		t.Fatalf("RollEffectSave() error = %v", err)
	}
	return a, e
}

func checkAddedEffectReaders(t *testing.T, visible bool) {
	t.Helper()
	const restrained = "effect:web-restrained"
	a, e := failedWebSave(t, visible)
	if cardOf(t, byLabel(t, a.get(t, a.master), "Toren"), restrained) == nil {
		t.Fatal("the master reads no added effect")
	}
	if got := cardOf(t, byLabel(t, a.get(t, a.caio), "Toren"), restrained) != nil; got != visible {
		t.Errorf("Toren's player reads the card of the added effect = %v, want %v", got, visible)
	}
	read := slices.ContainsFunc(logEntries(a.log(t, a.caio, e)), func(l *playv1.CombatLogEntry) bool { return l.GetEffect().GetSourceKey() == restrained })
	if read != visible {
		t.Errorf("Toren's player's log has a line of the added effect = %v, want %v", read, visible)
	}
}
