package characters

import (
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/advantage"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// A saving throw against a spell names the item whose advantage holds against spells (the Mantle of Spell
// Resistance), from the sheet's hint to the source's sentence; unattuned it gives nothing. A magical effect that is
// no spell would need a kind of its own.
func TestTheMantleOfSpellResistanceNamesItselfOnASaveAgainstASpell(t *testing.T) {
	t.Parallel()
	c, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	const item = "item:mantle-of-spell-resistance"
	for _, attuned := range []bool{true, false} {
		d := rules.Derive(rules.Build{
			Classes:    []rules.ClassLevel{{Class: "class:wizard", Level: 1}},
			MagicItems: []rules.SheetMagicItem{{Key: item, Attuned: attuned}},
		}, c)
		var tagged []combat.TaggedSave
		for _, s := range traitsOf(c, d).TaggedSaves {
			tagged = append(tagged, taggedSave(s))
		}
		sources := combat.SaveMode(combat.SaveScene{
			Creature: combat.Creature{TaggedSaves: tagged}, Ability: "wis", EffectVisible: true, Against: []string{combat.AgainstMagic},
		})
		var texts []string
		for _, s := range sources {
			texts = append(texts, advantage.TextContext{Self: true, Names: c.NamePT}.Sentence(s))
		}
		want := c.NamePT(item) + ":"
		named := len(texts) == 1 && strings.HasPrefix(texts[0], want)
		if attuned && !named {
			t.Errorf("attuned: sources %q, want one that begins with %q", texts, want)
		}
		if !attuned && len(texts) != 0 {
			t.Errorf("unattuned: sources %q, want none", texts)
		}
	}
}

func taggedSave(t link.TaggedSave) combat.TaggedSave {
	return combat.TaggedSave{Source: t.Source, Against: t.Against, Abilities: t.Abilities, Disadvantage: t.Disadvantage}
}
