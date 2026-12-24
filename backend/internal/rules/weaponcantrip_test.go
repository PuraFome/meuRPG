package rules

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// The weapon attack cantrips as the sheet derives them. Every name is invented.

const (
	emberSpell = "spell:lamina-de-brasa@mesa"
	boneSpell  = "spell:frio-nos-ossos@mesa"
)

func cantripEntry(key, name string, rng TableRange, w *TableSpellWeaponAttack) TableSpell {
	return TableSpell{
		TableEntry: TableEntry{Key: key, NamePT: name}, School: "school:evocation",
		CastingTime: TableCastingTime{Unit: CastAction}, Range: rng, Duration: TableDuration{Kind: DurationInstantaneous},
		Components: TableComponents{Verbal: true}, Classes: []string{"class:wizard"}, DescPT: []string{"Um golpe de teste."},
		Target: SpellTarget{Kind: TargetCreature}, WeaponAttack: w,
	}
}

func cantripOverlay(t *testing.T, subclasses ...TableSubclass) *Content {
	t.Helper()
	return withOverlay(t, Overlay{Revision: 1, Subclasses: subclasses, Spells: cantripSpells()})
}

// cantripSpells are the two weapon attack cantrips of these tests.
func cantripSpells() []TableSpell {
	return []TableSpell{
		cantripEntry(emberSpell, "Lâmina de Brasa", TableRange{Kind: RangeTouch}, &TableSpellWeaponAttack{
			Hit: &TableSpellTierDamage{Type: "damage-type:thunder", PerTier: "1d8"},
			Second: &TableSpellSecondCreature{WithinFt: 5, Damage: TableSpellTierDamage{
				Type: "damage-type:fire", PerTier: "1d8", AddsModifier: true,
			}},
		}),
		cantripEntry(boneSpell, "Frio nos Ossos", TableRange{Kind: RangeRanged, DistanceFt: 10}, &TableSpellWeaponAttack{
			Hit:    &TableSpellTierDamage{Type: "damage-type:cold", Dice: "1d6", PerTier: "1d6"},
			OnMove: &TableSpellTierDamage{Type: "damage-type:cold", PerTier: "1d8"},
		}),
	}
}

func cantripBuild(class string, level int) Build {
	b := standard(class, level)
	b.BaseScores[INT] = 15
	b.Cantrips = []string{emberSpell, boneSpell}
	b.Weapons = []string{"equipment:dagger", "equipment:glaive", "equipment:shortbow", "equipment:handaxe"}
	b.Carried = []string{"equipment:handaxe"}
	return b
}

func TestWeaponCantripRows(t *testing.T) {
	t.Parallel()
	c := cantripOverlay(t)
	d := Derive(cantripBuild("class:wizard", 5), c)
	var got []string
	for _, a := range d.Attacks {
		if a.CastSpellKey != "" {
			got = append(got, a.Key)
		}
	}
	want := []string{
		emberSpell + "@equipment:dagger", emberSpell + "@equipment:glaive",
		boneSpell + "@equipment:dagger", boneSpell + "@equipment:glaive",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	checkRows(t, d, map[string]int{want[0]: 5, want[1]: 5, want[2]: 5, want[3]: 10})
	ember, _ := attackOf(d, want[0])
	second := ember.CantripAdds.Second
	if second == nil || second.Count != 1 || second.Sides != 8 || second.Bonus != 3 || second.WithinFt != 5 || ember.CantripAdds.Hit.Count != 1 || ember.CantripAdds.OnMove != nil {
		t.Errorf("Lâmina de Brasa adds %+v, want 1d8 on the hit and 1d8 + 3 within 5 ft", ember.CantripAdds)
	}
	if d := Derive(cantripBuild("class:fighter", 5), c); slices.ContainsFunc(d.Attacks, func(a Attack) bool { return a.CastSpellKey != "" }) {
		t.Errorf("a fighter has cantrip rows: %+v", d.Attacks)
	}
}

// checkRows checks each row is its weapon's line, with the reach given and no throw.
func checkRows(t *testing.T, d Derived, reaches map[string]int) {
	t.Helper()
	for key, reach := range reaches {
		row, _ := attackOf(d, key)
		weapon, _ := attackOf(d, row.WeaponKey)
		if row.Kind != "weapon" || !row.WholeAction() || row.RangeFt != reach || row.LongRangeFt != 0 || row.Thrown || row.ReachFt != 0 {
			t.Errorf("%s = %+v, want a weapon line of %d ft with no throw", key, row, reach)
		}
		if row.AttackBonus != weapon.AttackBonus || row.Damage != weapon.Damage || row.DamageDice != weapon.DamageDice || row.Light != weapon.Light {
			t.Errorf("%s = %+v, want the weapon's numbers %+v", key, row, weapon)
		}
	}
}

// A cantrip picked through a class's feature is made with that class's ability, whatever the order of the classes;
// one a grant gives with no ability, to a character no class casts for, has no rows.
func TestAPactOfTheTomeWeaponCantripUsesTheWarlocksAbility(t *testing.T) {
	t.Parallel()
	c := cantripOverlay(t)
	warlock := ClassLevel{Class: "class:warlock", Level: 3}
	wizard := ClassLevel{Class: "class:wizard", Level: 5}
	for _, classes := range [][]ClassLevel{{wizard, warlock}, {warlock, wizard}} {
		b := cantripBuild("class:wizard", 5)
		b.Classes, b.Cantrips = classes, nil
		b.BaseScores[CHA] = 18
		b.FeatureChoices = []string{"feature:pact-of-the-tome", ScopedChoice("feature:pact-of-the-tome", emberSpell)}
		d := Derive(b, c)
		row, ok := attackOf(d, emberSpell+"@equipment:dagger")
		if !ok || row.CantripAdds.Second.Bonus != 4 {
			t.Errorf("%v: row = %+v (%v), want the warlock's Charisma +4", classes, row.CantripAdds, ok)
		}
	}
}

func TestWeaponCantripAdditionsByTier(t *testing.T) {
	t.Parallel()
	c := cantripOverlay(t)
	for _, tc := range []struct {
		level       int
		ember, bone string
	}{
		{1, "outra criatura a até 1,5 m: 3 de fogo", "+1d6 de frio no acerto"},
		{4, "outra criatura a até 1,5 m: 3 de fogo", "+1d6 de frio no acerto"},
		{5, "+1d8 trovejante no acerto; outra criatura a até 1,5 m: 1d8 + 3 de fogo", "+2d6 de frio no acerto; 1d8 de frio se o alvo se mover"},
		{11, "+2d8 trovejante no acerto; outra criatura a até 1,5 m: 2d8 + 3 de fogo", "+3d6 de frio no acerto; 2d8 de frio se o alvo se mover"},
	} {
		d := Derive(cantripBuild("class:wizard", tc.level), c)
		ember, _ := attackOf(d, emberSpell+"@equipment:dagger")
		bone, _ := attackOf(d, boneSpell+"@equipment:dagger")
		if ember.CastAddsPT != tc.ember || bone.CastAddsPT != tc.bone {
			t.Errorf("level %d adds %q and %q, want %q and %q", tc.level, ember.CastAddsPT, bone.CastAddsPT, tc.ember, tc.bone)
		}
	}
}

func TestAWeaponCantripThatIsWrongIsRefusedAtItsField(t *testing.T) {
	t.Parallel()
	base := loadForTest(t)
	good := func() TableSpell {
		return cantripEntry(emberSpell, "Lâmina de Brasa", TableRange{Kind: RangeTouch}, &TableSpellWeaponAttack{
			Second: &TableSpellSecondCreature{WithinFt: 30, Damage: TableSpellTierDamage{Type: "damage-type:fire", AddsModifier: true}},
		})
	}
	if _, err := base.With(Overlay{Revision: 1, Spells: []TableSpell{good()}}); err != nil {
		t.Fatalf("the modifier alone: %v", err)
	}
	for _, tc := range []struct {
		field  string
		mutate func(*TableSpell)
	}{
		{"weapon_attack", func(s *TableSpell) { s.WeaponAttack = &TableSpellWeaponAttack{} }},
		{"level", func(s *TableSpell) { s.Level = 1 }},
		{"casting_time.unit", func(s *TableSpell) { s.CastingTime.Unit = CastBonusAction }},
		{"target.kind", func(s *TableSpell) { s.Target = SpellTarget{Kind: TargetCreatures, Count: 2} }},
		{"range.kind", func(s *TableSpell) { s.Range = TableRange{Kind: RangeSight} }},
		{"weapon_attack", func(s *TableSpell) { s.Attack = "melee" }},
		{"weapon_attack.hit.per_tier", func(s *TableSpell) { s.WeaponAttack.Hit = &TableSpellTierDamage{Type: "damage-type:fire"} }},
		{"weapon_attack.hit.per_tier", func(s *TableSpell) {
			s.WeaponAttack.Hit = &TableSpellTierDamage{Type: "damage-type:fire", Dice: "1d6", PerTier: "1d8"}
		}},
		{"weapon_attack.hit.adds_modifier", func(s *TableSpell) {
			s.WeaponAttack.Hit = &TableSpellTierDamage{Type: "damage-type:fire", PerTier: "1d8", AddsModifier: true}
		}},
		{"weapon_attack.on_move.damage_type_key", func(s *TableSpell) { s.WeaponAttack.OnMove = &TableSpellTierDamage{PerTier: "1d8"} }},
		{"weapon_attack.second.damage.dice", func(s *TableSpell) { s.WeaponAttack.Second.Damage.Dice = "1d8+1" }},
		{"weapon_attack.second.within_ft", func(s *TableSpell) { s.WeaponAttack.Second.WithinFt = 35 }},
		{"weapon_attack.second.within_ft", func(s *TableSpell) { s.WeaponAttack.Second.WithinFt = 12 }},
	} {
		s := good()
		tc.mutate(&s)
		_, err := base.With(Overlay{Revision: 1, Spells: []TableSpell{s}})
		oe, ok := errors.AsType[*OverlayError](err)
		if !ok || !slices.ContainsFunc(oe.Violations(), func(v *OverlayError) bool { return strings.HasSuffix(v.Field, "."+tc.field) }) {
			t.Errorf("%s: error = %v, want a violation at it", tc.field, err)
		}
	}
}

// A weapon rule's reach is the row's too, as far as the spell's own distance goes.
func TestAWeaponCantripRowTakesTheReachOfAWeaponRule(t *testing.T) {
	t.Parallel()
	o := stateOverlay([]Effect{{Type: "weapon_rule", Weapon: WeaponAny, ReachFt: 10}})
	c := cantripOverlay(t, o.Subclasses...)
	b := cantripBuild("class:wizard", 5)
	b.Classes = []ClassLevel{{Class: "class:fighter", Level: 3, Subclass: stateSubclass}, {Class: "class:wizard", Level: 2}}
	d := Derive(b, c)
	for key, reach := range map[string]int{emberSpell + "@equipment:dagger": 5, boneSpell + "@equipment:dagger": 10} {
		row, ok := attackOf(d, key)
		if reachFt := map[int]int{5: 0, 10: 10}[reach]; !ok || row.RangeFt != reach || row.ReachFt != reachFt {
			t.Errorf("%s: range %d, reach %d, want %d and %d", key, row.RangeFt, row.ReachFt, reach, reachFt)
		}
	}
}

// A monk's weapon gives the bonus unarmed strike; the cantrip made with it does not, as it is no Attack action.
func TestAWeaponCantripRowIsNoMartialArtsAttack(t *testing.T) {
	t.Parallel()
	b := cantripBuild("class:wizard", 5)
	b.Classes = []ClassLevel{{Class: "class:monk", Level: 1}, {Class: "class:wizard", Level: 4}}
	d := Derive(b, cantripOverlay(t))
	weapon, _ := attackOf(d, "equipment:dagger")
	row, ok := attackOf(d, emberSpell+"@equipment:dagger")
	if !ok || !weapon.MartialArts || row.MartialArts {
		t.Errorf("weapon martial arts %v, row %v, want true and false", weapon.MartialArts, row.MartialArts)
	}
}

// A negative casting modifier takes from the dice; with no dice yet there is nothing to add, and nothing is said.
func TestAWeaponCantripWithANegativeModifier(t *testing.T) {
	t.Parallel()
	c := cantripOverlay(t)
	for level, want := range map[int]string{
		1: "",
		5: "+1d8 trovejante no acerto; outra criatura a até 1,5 m: 1d8 - 2 de fogo",
	} {
		b := cantripBuild("class:wizard", level)
		b.BaseScores[INT] = 5
		row, _ := attackOf(Derive(b, c), emberSpell+"@equipment:dagger")
		if row.CastAddsPT != want {
			t.Errorf("level %d adds %q, want %q", level, row.CastAddsPT, want)
		}
		if level == 1 && row.CantripAdds != nil {
			t.Errorf("level 1: additions %+v, want none", row.CantripAdds)
		}
	}
}

func TestCantripSpellKey(t *testing.T) {
	t.Parallel()
	for key, want := range map[string]string{
		"spell:lamina-de-brasa@mesa@equipment:dagger":        emberSpell,
		"spell:lamina-de-brasa@mesa@equipment:faca@mesa":     emberSpell,
		"spell:lamina-de-brasa@mesa@pseudo:feature:x@mesa#2": emberSpell,
		emberSpell:        emberSpell,
		"spell:fire-bolt": "spell:fire-bolt",
		"":                "",
	} {
		if got := CantripSpellKey(key); got != want {
			t.Errorf("CantripSpellKey(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestHeldSpell(t *testing.T) {
	t.Parallel()
	names := func(key string) string { return "nome de " + key }
	key, name := HeldSpell(emberSpell+"@equipment:dagger", "Lâmina de Brasa com Adaga", names)
	if key != emberSpell || name != "nome de "+emberSpell {
		t.Errorf("a held line = %q, %q", key, name)
	}
	if key, name = HeldSpell("spell:fire-bolt", "Raio de Fogo", names); key != "spell:fire-bolt" || name != "Raio de Fogo" {
		t.Errorf("a held spell = %q, %q, want it as it is", key, name)
	}
}

// The longest key a row can have: a table spell's and a table weapon line's, each with the longest slug.
func TestMaxAttackKeyLenHoldsTheLongestRow(t *testing.T) {
	t.Parallel()
	slug := strings.Repeat("a", MaxSlugLength) + tableSuffix
	set := ""
	for _, d := range optionSetDefs {
		if len(d.Name) > len(set) {
			set = d.Name
		}
	}
	line := PseudoWeaponKey(OptionKeyPrefix+set+":"+slug, maxFeatureEffects)
	if key := "spell:" + slug + "@" + line; len(key) > MaxAttackKeyLen {
		t.Errorf("a row key has %d characters, the limit is %d", len(key), MaxAttackKeyLen)
	}
}

// A weapon rule whose line is the dagger changes the cantrip made with the dagger too, and no other row.
func TestAWeaponRuleOfTheDaggerChangesItsCantrip(t *testing.T) {
	t.Parallel()
	rule := stateOverlay([]Effect{{Type: "weapon_rule", Weapon: WeaponAny, Line: "equipment:dagger", AttackBonus: 2}})
	c := cantripOverlay(t, rule.Subclasses...)
	b := cantripBuild("class:wizard", 5)
	plain := Derive(b, c)
	b.Classes = []ClassLevel{{Class: "class:fighter", Level: 3, Subclass: stateSubclass}, {Class: "class:wizard", Level: 2}}
	d := Derive(b, c)
	row, ok := attackOf(d, emberSpell+"@equipment:dagger")
	weapon, _ := attackOf(d, "equipment:dagger")
	other, _ := attackOf(d, emberSpell+"@equipment:glaive")
	glaive, _ := attackOf(d, "equipment:glaive")
	was, _ := attackOf(plain, "equipment:dagger")
	if !ok || row.AttackBonus != weapon.AttackBonus || weapon.AttackBonus < was.AttackBonus+2 || other.AttackBonus != glaive.AttackBonus {
		t.Errorf("dagger %d (was %d), its cantrip %d, glaive %d, its cantrip %d", weapon.AttackBonus, was.AttackBonus, row.AttackBonus, glaive.AttackBonus, other.AttackBonus)
	}
}
