package contestrule

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/rollnote"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

func TestABonusNoteGivesNoMode(t *testing.T) {
	t.Parallel()
	notes := []rollnote.Note{{Kind: rollnote.EffectBonus, Adv: true, Value: 2}, {Kind: rollnote.Help, Adv: true}}
	if NotesMode(notes[:1]) != combat.CheckNormal || NotesMode(notes) != combat.CheckAdvantage {
		t.Errorf("modes = %v, %v", NotesMode(notes[:1]), NotesMode(notes))
	}
}
