package effectcard

import (
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

func TestAModifiersNumbersAreHeldToTheCardsBounds(t *testing.T) {
	t.Parallel()
	got := ModifierProto(rules.EffectModifier{Die: 500, Sign: -3, Value: 5000, AppliesTo: []string{rules.RollAppliesSave, "other"}})
	if got.GetDie() != 100 || got.GetSign() != -1 || got.GetValue() != 1000 || len(got.GetAppliesTo()) != 1 {
		t.Errorf("modifier = %v", got)
	}
}

func TestATableSpellHasNoNotesOfItsOwn(t *testing.T) {
	t.Parallel()
	mods := []rules.EffectModifier{{Kind: rules.ModifierCheckAdvantage, Abilities: []string{"str"}}}
	if len(ModifierTagsPT("spell:x", mods)) != 1 || len(NarratedNotesPT("spell:x", mods)) != 1 {
		t.Error("an SRD spell lost its tag or note")
	}
	if ModifierTagsPT("spell:x@mesa", mods) != nil || NarratedNotesPT("spell:x@mesa", mods) != nil {
		t.Error("a table spell got the SRD's notes")
	}
}
