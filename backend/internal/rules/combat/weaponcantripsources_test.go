package combat

import (
	"slices"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// Every way a character has a cantrip made with a weapon gives it attack lines: typed, picked through a
// feature or a race, or granted at will. A grant with a limit of uses gives none. The names are invented.

const (
	brasa        = "spell:lamina-de-brasa@mesa"
	brasaDagger  = brasa + "@equipment:dagger"
	brasaFeat    = "feat:brasa@mesa"
	brasaUses    = "brasas"
	dagger       = "equipment:dagger"
	shortbow     = "equipment:shortbow"
	warlockClass = "class:warlock"
)

// brasaSheet derives b with the table's cantrip and, when grant is set, a feat that grants it.
func brasaSheet(t *testing.T, b rules.Build, grant *rules.Effect) rules.Derived {
	t.Helper()
	o := rules.Overlay{Revision: 1, Spells: []rules.TableSpell{{
		Key: brasa, NamePT: "Lâmina de Brasa", School: "school:evocation",
		CastingTime: rules.TableCastingTime{Amount: 1, Unit: rules.CastAction}, Range: rules.TableRange{Kind: rules.RangeTouch},
		Duration: rules.TableDuration{Kind: rules.DurationInstantaneous}, Components: rules.TableComponents{Somatic: true},
		Classes: []string{"class:wizard"}, DescPT: []string{"Texto."}, Target: rules.SpellTarget{Kind: rules.TargetCreature},
		WeaponAttack: &rules.TableSpellWeaponAttack{Second: &rules.TableSpellSecondCreature{
			WithinFt: 5, Damage: rules.TableSpellTierDamage{Type: "damage-type:fire", AddsModifier: true},
		}},
	}}}
	if grant != nil {
		effects := []rules.Effect{*grant}
		if grant.Uses != "" {
			effects = append(effects, rules.Effect{Type: "resource", Resource: grant.Uses, Max: "1", Recharge: rules.RechargeLongRest})
		}
		o.Feats = []rules.TableFeat{{TableEntry: rules.TableEntry{Key: brasaFeat, NamePT: "Brasas"}, DescPT: []string{"Texto."}, Effects: effects}}
		b.Feats = append(b.Feats, brasaFeat)
	}
	srd, err := rules.LoadSRD()
	if err != nil {
		t.Fatal(err)
	}
	c, err := srd.With(o)
	if err != nil {
		t.Fatalf("With() error = %v", err)
	}
	return rules.Derive(b, c)
}

// brasaHero is a level 3 character of the class with Intelligence +1 and Charisma +3, holding the weapon.
func brasaHero(class, weapon string, picks ...string) rules.Build {
	return rules.Build{
		BaseScores: map[rules.Ability]int{rules.STR: 14, rules.DEX: 14, rules.CON: 14, rules.INT: 12, rules.WIS: 10, rules.CHA: 16},
		Race:       "race:human", Background: "background:acolyte",
		Classes: []rules.ClassLevel{{Class: class, Level: 3}}, Weapons: []string{weapon}, FeatureChoices: picks,
	}
}

func elfHero(weapon string) rules.Build {
	b := brasaHero("class:fighter", weapon, rules.ScopedChoice("trait:high-elf-cantrip", brasa))
	b.Race, b.Subrace = "race:elf", "subrace:high-elf"
	return b
}

// brasaRows are the cantrip's attack lines of the sheet.
func brasaRows(d rules.Derived) []rules.Attack {
	return slices.DeleteFunc(slices.Clone(d.Attacks), func(a rules.Attack) bool { return a.CastSpellKey != brasa })
}

// wantOneRow checks the sheet has the dagger's line alone, with the casting modifier, and that no entry of the
// spell is offered to cast.
func wantOneRow(t *testing.T, d rules.Derived, modifier int) {
	t.Helper()
	rows := brasaRows(d)
	if len(rows) != 1 || rows[0].Key != brasaDagger {
		t.Fatalf("rows = %+v, want the dagger's alone", rows)
	}
	if s := rows[0].CantripAdds.Second; s == nil || s.Bonus != modifier {
		t.Errorf("second = %+v, want the modifier %d", s, modifier)
	}
	if entries := brasaEntries(d); len(entries) != 0 {
		t.Errorf("spell entries = %+v, want none", entries)
	}
}

func brasaEntries(d rules.Derived) []SpellOption {
	return slices.DeleteFunc(Options(d, TurnState{}, Usage{}).Spells, func(s SpellOption) bool { return s.Spell.Key != brasa })
}

func TestAWeaponCantripPickedForTheTomeHasItsLine(t *testing.T) {
	t.Parallel()
	b := brasaHero(warlockClass, dagger, "feature:pact-of-the-tome", rules.ScopedChoice("feature:pact-of-the-tome#cantrips", brasa))
	wantOneRow(t, brasaSheet(t, b, nil), 3)
}

func TestAWeaponCantripOfTheHighElfHasItsLine(t *testing.T) {
	t.Parallel()
	wantOneRow(t, brasaSheet(t, elfHero(dagger), nil), 1)
}

func TestAGrantedWeaponCantripHasItsLineWithTheGrantsAbility(t *testing.T) {
	t.Parallel()
	grant := rules.Effect{Type: "granted_spell", Spell: brasa, Ability: "cha"}
	wantOneRow(t, brasaSheet(t, brasaHero("class:fighter", dagger), &grant), 3)
}

// The same cantrip of the class and of a grant: one set of lines, the class's.
func TestAWeaponCantripOfTwoSourcesHasOneSetOfLines(t *testing.T) {
	t.Parallel()
	b := brasaHero("class:wizard", dagger)
	b.Cantrips = []string{brasa}
	grant := rules.Effect{Type: "granted_spell", Spell: brasa, Ability: "cha"}
	wantOneRow(t, brasaSheet(t, b, &grant), 1)
}

// wantOff checks the spell's one entry is off, and says whether it is for the missing melee weapon.
func wantOff(t *testing.T, d rules.Derived, noWeapon bool) {
	t.Helper()
	if rows := brasaRows(d); len(rows) != 0 {
		t.Errorf("rows = %+v, want none", rows)
	}
	entries := brasaEntries(d)
	if len(entries) != 1 || entries[0].Enabled || entries[0].Reason == nil {
		t.Fatalf("spell entries = %+v, want one, off", entries)
	}
	if got := entries[0].Reason.Code == ReasonNoMeleeWeapon; got != noWeapon {
		t.Errorf("reason = %s, want the missing weapon one: %v", entries[0].Reason.Code, noWeapon)
	}
}

// A grant with a limit of uses gives no line, which would spend no use, and its entry is off.
func TestAWeaponCantripWithALimitOfUsesHasNoLine(t *testing.T) {
	t.Parallel()
	grant := rules.Effect{Type: "granted_spell", Spell: brasa, Ability: "cha", Uses: brasaUses}
	wantOff(t, brasaSheet(t, brasaHero("class:fighter", dagger), &grant), false)
}

func TestAWeaponCantripSaysThereIsNoMeleeWeaponOnlyThen(t *testing.T) {
	t.Parallel()
	wantOff(t, brasaSheet(t, elfHero(shortbow), nil), true)
	// Typed by a character no class of which casts: there is a dagger, so that is not what is missing.
	b := brasaHero("class:fighter", dagger)
	b.Cantrips = []string{brasa}
	wantOff(t, brasaSheet(t, b, nil), false)
}
