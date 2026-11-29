package characters

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// The combat traits of a stored sheet carry the resistance of an attuned Ring of Fire Resistance,
// and carry none from the same ring unattuned.
func TestTheCombatTraitsOfAStoredSheetCarryTheResistanceOfAnAttunedRing(t *testing.T) {
	t.Parallel()
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatalf("LoadSRD: %v", err)
	}
	const ring = "item:ring-of-resistance-fire"
	for name, attuned := range map[string]bool{"attuned": true, "unattuned": false} {
		doc, err := storeJSON.Marshal(&charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 15, Dexterity: 14, Constitution: 13, Intelligence: 12, Wisdom: 10, Charisma: 8},
			RaceKey:    "race:human",
			Background: &charactersv1.FullSheet_BackgroundKey{BackgroundKey: "background:acolyte"},
			Classes:    []*charactersv1.ClassLevel{{ClassKey: "class:fighter", Level: 1}},
			MagicItems: []*charactersv1.SheetMagicItem{{Key: ring, Attuned: attuned, Id: "ring-1"}},
		}}})
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		sheet, err := loadSheet("c1", doc)
		if err != nil {
			t.Fatalf("%s: loadSheet: %v", name, err)
		}
		traits := traitsOf(srd, rules.Derive(buildOf(sheet.GetFull()), srd))
		found := false
		for _, r := range traits.Resistances {
			if r.Source == ring {
				found = true
			}
		}
		if found != attuned {
			t.Errorf("%s: a resistance sourced from the ring = %v, want %v (resistances %v)", name, found, attuned, traits.Resistances)
		}
	}
}
