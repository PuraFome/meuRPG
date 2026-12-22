package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A save left to the master keeps its window open, and the player no longer answers it: the question of their roll ends, with the
// Inspiration back once, and the master rolls.

type handedSave struct {
	name   string
	window playv1.ReactionKind
	hold   func(t *testing.T, die, spent bool) *savedHold
	hand   func(t *testing.T, h *savedHold, windowID string)
	roll   func(t *testing.T, h *savedHold, windowID string)
}

var handedSaves = []handedSave{
	{
		"a concentration save", playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE, concentrationHold,
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.resolveConcentration(t, h.f.ana, h.f.e, windowID, func(r *playv1.ResolveConcentrationSaveRequest) {
				r.Roll = &playv1.ResolveConcentrationSaveRequest_HandToMaster{HandToMaster: true}
			}); err != nil {
				t.Fatalf("ResolveConcentrationSave(hand to the master) error = %v", err)
			}
		},
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.resolveConcentration(t, h.f.master, h.f.e, windowID, concentrationFace(15)); err != nil {
				t.Errorf("the master's roll of the save error = %v", err)
			}
		},
	},
	{
		"an effect's save", playv1.ReactionKind_REACTION_KIND_EFFECT_SAVE,
		func(t *testing.T, die, spent bool) *savedHold {
			t.Helper()
			h, _ := effectHold(t, die, spent)
			return h
		},
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.rollEffectSave(t, h.f.caio, h.f.e, windowID, func(r *playv1.RollEffectSaveRequest) {
				r.Roll = &playv1.RollEffectSaveRequest_DelegateToMaster{DelegateToMaster: true}
			}); err != nil {
				t.Fatalf("RollEffectSave(delegate) error = %v", err)
			}
		},
		func(t *testing.T, h *savedHold, windowID string) {
			t.Helper()
			if _, err := h.f.rollEffectSave(t, h.f.master, h.f.e, windowID, effectSaveFace(15)); err != nil {
				t.Errorf("the master's roll of the save error = %v", err)
			}
		},
	},
}

func TestAQuestionEndsWhenItsSaveIsLeftToTheMaster(t *testing.T) {
	t.Parallel()
	for _, c := range handedSaves {
		for _, k := range heldSaveKinds {
			t.Run(c.name+" with "+k.name, func(t *testing.T) {
				t.Parallel()
				h := c.hold(t, k.die, k.spent)
				w := h.f.windowOf(t, h.f.master, c.window)
				if w == nil {
					t.Fatal("the save's window is not open")
				}
				c.hand(t, h, w.GetId())
				h.want(t, c.name, true)
				nobodyHasQuestions(t, h.f.armed)
				c.roll(t, h, w.GetId())
			})
		}
	}
}
