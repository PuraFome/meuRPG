package contestrule

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

func TestAHiddenSourceIsMaskedForAllButTheMaster(t *testing.T) {
	t.Parallel()
	n := Note{Kind: "frightened", Label: "Amedrontado"}.Judged(true)
	if got := n.Proto(false); got.GetKind() != "other" || got.GetLabelPt() == "Amedrontado" {
		t.Errorf("the owner reads %v", got)
	}
	if got := n.Proto(true); got.GetKind() != "frightened" || got.GetLabelPt() != "Amedrontado" {
		t.Errorf("the master reads %v", got)
	}
}

func TestABonusNoteGivesNoMode(t *testing.T) {
	t.Parallel()
	notes := []Note{{Kind: NoteEffectBonus, Adv: true, Value: 2}, {Kind: NoteHelp, Adv: true}}
	if NotesMode(notes[:1]) != combat.CheckNormal || NotesMode(notes) != combat.CheckAdvantage {
		t.Errorf("modes = %v, %v", NotesMode(notes[:1]), NotesMode(notes))
	}
}
