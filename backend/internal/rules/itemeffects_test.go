package rules

import (
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// A magic item of the sheet is a source of effects while it is active.

const fireRing = "item:ring-of-resistance-fire"

func itemBuild(items ...SheetMagicItem) Build {
	return Build{
		BaseScores: map[Ability]int{STR: 15, DEX: 14, CON: 13, INT: 12, WIS: 10, CHA: 8},
		Race:       "race:human", Background: "background:acolyte",
		Classes:    []ClassLevel{{Class: "class:fighter", Level: 1}},
		MagicItems: items,
	}
}

func attuned(key string) SheetMagicItem { return SheetMagicItem{Key: key, Attuned: true} }

func hintOf(d Derived, source string) (Hint, bool) {
	i := slices.IndexFunc(d.Hints, func(h Hint) bool { return h.Source == source })
	if i < 0 {
		return Hint{}, false
	}
	return d.Hints[i], true
}

func TestAnAttunedFireRingShowsItsReminderAndItsResistanceOnTheSheet(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	on := Derive(itemBuild(attuned(fireRing)), c)
	h, ok := hintOf(on, fireRing)
	if !ok {
		t.Fatalf("no reminder for the attuned ring: %+v", on.Hints)
	}
	want := c.c.resistanceText(fireRing, &Effect{Type: "resistance", DamageTypes: []string{"damage-type:fire"}})
	if h.Mode != "note" || h.TextPT != want || !strings.Contains(want, c.c.namePT("damage-type:fire")) {
		t.Errorf("reminder = %+v, want the note %q", h, want)
	}
	if !slices.Contains(on.Resistances, ChoiceResistance{DamageType: "damage-type:fire", DamageTypePT: c.c.namePT("damage-type:fire"), SourceKey: fireRing}) {
		t.Errorf("Resistances = %+v, want fire from the ring", on.Resistances)
	}
	off := Derive(itemBuild(SheetMagicItem{Key: fireRing}), c)
	if _, ok := hintOf(off, fireRing); ok {
		t.Errorf("the unattuned ring shows a reminder: %+v", off.Hints)
	}
	if slices.ContainsFunc(off.Resistances, func(r ChoiceResistance) bool { return r.SourceKey == fireRing }) {
		t.Errorf("the unattuned ring is among the Resistances: %+v", off.Resistances)
	}
}

// Each item of the catalog that gives a resistance or an immunity, by what it covers.
func TestEachMagicItemGivesItsResistanceAndImmunityToTheSheet(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	cases := map[string]string{
		"item:boots-of-the-winterlands":        "damage-type:cold",
		"item:brooch-of-shielding":             "damage-type:force",
		"item:ring-of-warmth":                  "damage-type:cold",
		"item:periapt-of-proof-against-poison": "damage-type:poison",
		"item:ring-of-resistance-acid":         "damage-type:acid",
		"item:ring-of-resistance-cold":         "damage-type:cold",
		"item:ring-of-resistance-fire":         "damage-type:fire",
		"item:ring-of-resistance-force":        "damage-type:force",
		"item:ring-of-resistance-lightning":    "damage-type:lightning",
		"item:ring-of-resistance-necrotic":     "damage-type:necrotic",
		"item:ring-of-resistance-poison":       "damage-type:poison",
		"item:ring-of-resistance-psychic":      "damage-type:psychic",
		"item:ring-of-resistance-radiant":      "damage-type:radiant",
		"item:ring-of-resistance-thunder":      "damage-type:thunder",
		"item:armor-of-invulnerability":        DamageTypeNonmagicalBPS,
	}
	for key, damageType := range cases {
		d := Derive(itemBuild(attuned(key)), c)
		r, ok := resistanceOf(c.Resistances(d), key)
		if !ok || r.Source != key || r.NamePT == "" {
			t.Errorf("%s: Resistances = %+v, want an entry from the item with its Portuguese name", key, c.Resistances(d))
			continue
		}
		if damageType == DamageTypeNonmagicalBPS {
			if !r.Nonmagical || len(r.DamageTypes) != 3 {
				t.Errorf("%s: %+v, want the nonmagical bludgeoning, piercing and slashing", key, r)
			}
			continue
		}
		if !slices.Contains(r.DamageTypes, damageType) {
			t.Errorf("%s: DamageTypes = %v, want %s", key, r.DamageTypes, damageType)
		}
	}
	d := Derive(itemBuild(attuned("item:periapt-of-proof-against-poison")), c)
	ci := c.ConditionImmunities(d)
	if len(ci) != 1 || ci[0].Source != "item:periapt-of-proof-against-poison" || ci[0].NamePT == "" || !slices.Equal(ci[0].Conditions, []string{"condition:poisoned"}) {
		t.Errorf("ConditionImmunities = %+v, want poisoned from the periapt", ci)
	}
	if r, _ := resistanceOf(c.Resistances(d), "item:periapt-of-proof-against-poison"); r.Kind != ResistanceKindImmune {
		t.Errorf("the periapt gives %+v, want an immunity to poison damage", r)
	}
	// An immunity and nonmagical damage stay reminders: they are no entry of the sheet's resistances.
	if len(d.Resistances) != 0 {
		t.Errorf("Resistances = %+v, want none", d.Resistances)
	}
	if got := c.Resistances(Derive(itemBuild(attuned("item:ring-of-resistance")), c)); len(got) != 0 {
		t.Errorf("the family gives %+v, want nothing", got)
	}
}

func TestThreeAttunedRingsOfResistanceAllGiveTheirType(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	d := Derive(itemBuild(attuned("item:ring-of-resistance-acid"), attuned(fireRing), attuned("item:ring-of-resistance-thunder")), c)
	var types []string
	for _, r := range d.Resistances {
		types = append(types, r.DamageType)
	}
	if !slices.Equal(types, []string{"damage-type:acid", "damage-type:fire", "damage-type:thunder"}) {
		t.Errorf("Resistances = %v, want the three types", types)
	}
	if got := len(c.Resistances(d)); got != 3 {
		t.Errorf("Content.Resistances has %d entries, want 3", got)
	}
}

func TestAnItemThatAsksForAttunementGivesNothingUnattunedButTheOneThatAsksNoneDoes(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	d := Derive(itemBuild(SheetMagicItem{Key: fireRing}, SheetMagicItem{Key: "item:armor-of-invulnerability"}), c)
	if got := c.Resistances(d); len(got) != 0 || len(d.ItemEffects) != 0 || len(d.Resistances) != 0 {
		t.Errorf("unattuned items give %+v, %v, %+v, want nothing", got, d.ItemEffects, d.Resistances)
	}
	const periapt = "item:periapt-of-proof-against-poison"
	if c.AttunementAsked(periapt) {
		t.Fatal("the periapt asks for attunement: pick another item for this case")
	}
	d = Derive(itemBuild(SheetMagicItem{Key: periapt}), c)
	if got := c.ConditionImmunities(d); len(got) != 1 {
		t.Errorf("the unattuned periapt gives %+v, want poisoned", got)
	}
}

func TestTheSameItemListedTwiceGivesItsEffectsOnce(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	d := Derive(itemBuild(attuned(fireRing), SheetMagicItem{Key: fireRing, Attuned: true, ID: "2"}), c)
	if got := c.Resistances(d); len(got) != 1 {
		t.Errorf("Resistances = %+v, want one entry", got)
	}
	if len(d.Resistances) != 1 {
		t.Errorf("sheet Resistances = %+v, want fire once", d.Resistances)
	}
	n := 0
	for _, h := range d.Hints {
		if h.Source == fireRing {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d reminders from the ring, want 1", n)
	}
}

func TestAMagicItemIsNoFeatureOfTheSheetAndOwnsNothing(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	d := Derive(itemBuild(attuned(fireRing)), c)
	if HasFeature(d, fireRing) || slices.ContainsFunc(d.Features, func(f Feature) bool { return strings.HasPrefix(f.Key, "item:") }) {
		t.Errorf("Features = %+v, want no item", d.Features)
	}
	if !slices.Equal(d.ItemEffects, []string{fireRing}) {
		t.Errorf("ItemEffects = %v", d.ItemEffects)
	}
	x := &deriver{b: itemBuild(attuned(fireRing)), c: c.c, d: &Derived{}}
	x.collectEffects()
	if x.owned[fireRing] {
		t.Error("the item key is among the keys the sheet owns")
	}
}

func TestWithoutEffectsOfTakesOneKeyOutOfACopy(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := itemBuild(attuned(fireRing))
	before := Derive(b, c)
	cp := c.WithoutEffectsOf(fireRing)
	after := Derive(b, cp)
	if got := cp.Resistances(after); len(got) != 0 || len(after.Resistances) != 0 {
		t.Errorf("the copy gives %+v, %+v, want nothing", got, after.Resistances)
	}
	if !reflect.DeepEqual(before.Issues, after.Issues) {
		t.Errorf("issues changed: %+v then %+v", before.Issues, after.Issues)
	}
	if again := Derive(b, c); len(c.Resistances(again)) != 1 || len(again.Resistances) != 1 {
		t.Errorf("the loaded content lost the ring: %+v", c.Resistances(again))
	}
	if !cp.AttunementAsked(fireRing) || cp.MagicItemNamePT(fireRing) == "" {
		t.Error("the copy lost more than the effects of the key")
	}
	// A trait's resistance goes the same way.
	tiefling := Build{BaseScores: b.BaseScores, Race: "race:tiefling", Background: b.Background, Classes: b.Classes}
	if len(c.Resistances(Derive(tiefling, c))) == 0 {
		t.Fatal("the tiefling resists nothing in the loaded content")
	}
	if got := c.WithoutEffectsOf("trait:hellish-resistance").Resistances(Derive(tiefling, c)); slices.ContainsFunc(got, func(r Resistance) bool { return r.Source == "trait:hellish-resistance" }) {
		t.Errorf("the copy still gives the trait's resistance: %+v", got)
	}
}

func TestItemEffectsFileLoadsOnlyForACatalogItemThatIsNoFamily(t *testing.T) {
	t.Parallel()
	load := func(key string) error {
		c := loadForTest(t).c
		c.effects = map[string][]*Effect{}
		body := `{"effects":{"` + key + `":[{"type":"resistance","damage_types":["damage-type:fire"]}]}}`
		return c.loadEffectFile(fstest.MapFS{"effects/item_effects.json": {Data: []byte(body)}}, "effects/item_effects.json")
	}
	if err := load(fireRing); err != nil {
		t.Errorf("a catalog item: %v", err)
	}
	for _, key := range []string{"item:ring-of-resistance", "item:nope", "weapon:longsword"} {
		if err := load(key); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: err = %v, want a refusal", key, err)
		}
	}
}

// A race's resistance and an item's to the same damage type list the type once on the sheet, with the race's source.
func TestATieflingAttunedToTheFireRingListsFireOnceWithTheRacesSource(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	b := itemBuild(attuned(fireRing))
	b.Race = "race:tiefling"
	d := Derive(b, c)
	var fire []ChoiceResistance
	for _, r := range d.Resistances {
		if r.DamageType == "damage-type:fire" {
			fire = append(fire, r)
		}
	}
	if len(fire) != 1 || fire[0].SourceKey == fireRing {
		t.Errorf("fire in Resistances = %+v, want one entry from the race's trait", fire)
	}
	var sources []string
	for _, r := range c.Resistances(d) {
		if slices.Contains(r.DamageTypes, "damage-type:fire") {
			sources = append(sources, r.Source)
		}
	}
	if !slices.Contains(sources, "trait:hellish-resistance") || !slices.Contains(sources, fireRing) {
		t.Errorf("Content.Resistances fire sources = %v, want the race's trait and %s", sources, fireRing)
	}
}
