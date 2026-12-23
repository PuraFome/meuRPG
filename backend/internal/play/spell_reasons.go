package play

import (
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/apiwords"
)

// explainSpellReasons writes, on every disabled spell line of the turn, the sentence of its reason
// with the spell's name in it. NO_SLOT, REACTION_ONLY_WHEN_HIT and REACTION_ONLY keep the short words of
// the screen: NO_SLOT repeats on every spell row (the slot rows above the list are the one explanation), and
// a reaction row already says that the app asks when the trigger happens. The sentence is the same for the
// master and for a player: nothing in it is a cause a player may not read (RN-20).
func explainSpellReasons(o *rulesv1.TurnOptions) {
	for _, sp := range o.GetSpells() {
		if text := apiwords.SpellReasonSentence(sp.GetReason().GetCode(), spellNameOf(sp.GetSpell()), sp.GetEconomy()); text != "" {
			sp.Reason.TextPt = text
		}
	}
	for _, a := range o.GetAttacks() {
		if a.GetAttack().GetKind() == rulesv1.AttackKind_ATTACK_KIND_SPELL {
			if text := apiwords.SpellReasonSentence(a.GetReason().GetCode(), spellNameOf(a.GetAttack()), rulesv1.ActionEconomy_ACTION_ECONOMY_UNSPECIFIED); text != "" {
				a.Reason.TextPt = text
			}
		}
	}
}

// namedByKey is what carries a content key and the names of a spell: a Spell, or the Attack of a cantrip.
type namedByKey interface {
	GetName() string
	GetNamePt() string
	GetKey() string
}

// spellNameOf is the Portuguese name of the spell, or the English one, or its key.
func spellNameOf(n namedByKey) string {
	switch {
	case n.GetNamePt() != "":
		return n.GetNamePt()
	case n.GetName() != "":
		return n.GetName()
	}
	return n.GetKey()
}
