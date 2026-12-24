package spellreason

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

func TestTheReasonNamesTheSpellAndOtherCodesKeepTheirWords(t *testing.T) {
	t.Parallel()
	line := func(code rulesv1.DisabledReasonCode) *rulesv1.SpellOption {
		return &rulesv1.SpellOption{Spell: &rulesv1.Spell{Key: "spell:x", NamePt: "Bola de Fogo"}, Reason: &rulesv1.DisabledReason{Code: code, TextPt: "curto"}}
	}
	long := line(rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_CASTING_TIME_TOO_LONG)
	short := line(rulesv1.DisabledReasonCode_DISABLED_REASON_CODE_NO_SLOT)
	Explain(&rulesv1.TurnOptions{Spells: []*rulesv1.SpellOption{long, short}})
	if got := long.GetReason().GetTextPt(); got != "Bola de Fogo demora demais para conjurar em um combate." {
		t.Errorf("too long = %q", got)
	}
	if got := short.GetReason().GetTextPt(); got != "curto" {
		t.Errorf("no slot = %q, want the screen's words", got)
	}
}
