package rules

import (
	"slices"
	"testing"
)

// The high elf's cantrip is cast with Intelligence, whatever the class casts with (SRD 5.1, Elf, High Elf, Cantrip:
// "Intelligence is your spellcasting ability for it"). It reaches the sheet as a granted spell of the trait, at will.

const highElfCantrip = "trait:high-elf-cantrip"

// highElfOf is a high elf with Intelligence 16 (+3), Wisdom 14 and the fire bolt of the trait.
func highElfOf(class, subclass string) Build {
	b := choiceBuild("race:elf", "subrace:high-elf", ClassLevel{Class: class, Subclass: subclass, Level: 1},
		ScopedChoice(highElfCantrip, "spell:fire-bolt"))
	b.BaseScores[INT] = 15
	return b
}

func TestTheHighElfsCantripIsCastWithIntelligence(t *testing.T) {
	t.Parallel()
	c := loadForTest(t)
	for _, tc := range []struct {
		name, class, subclass string
		cantrips              []string
	}{
		{"a fighter", "class:fighter", "", nil},
		{"a rogue", "class:rogue", "", nil},
		{"a cleric with all of the class's cantrips", "class:cleric", "subclass:life", []string{"spell:guidance", "spell:light", "spell:sacred-flame"}},
		{"a wizard with all of the class's cantrips", "class:wizard", "", []string{"spell:light", "spell:mage-hand", "spell:ray-of-frost"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b := highElfOf(tc.class, tc.subclass)
			b.Cantrips = tc.cantrips
			d := Derive(b, c)
			if slices.ContainsFunc(d.Issues, func(is Issue) bool { return is.Code == IssueSpellCount }) {
				t.Errorf("issues = %v, want the elf's cantrip outside the class's count", d.Issues)
			}
			for _, k := range tc.cantrips {
				if !slices.ContainsFunc(d.Spells, func(s CharacterSpell) bool { return s.Spell.Key == k }) {
					t.Errorf("the class's cantrip %s left the sheet", k)
				}
			}
			wantElfGrant(t, d)
		})
	}
}

// wantElfGrant checks that the sheet grants the trait's fire bolt and nothing else, with Intelligence's numbers, and
// that a wizard's own numbers stay.
func wantElfGrant(t *testing.T, d Derived) {
	t.Helper()
	attack, dc := d.ProficiencyBonus+3, 8+d.ProficiencyBonus+3
	for _, sc := range d.Spellcasting {
		if sc.Class == "class:wizard" && (sc.Ability != INT || sc.AttackBonus != attack) {
			t.Errorf("wizard spellcasting = %+v, want the wizard's own numbers", sc)
		}
		if sc.Class == "class:cleric" && (sc.Ability != WIS || sc.AttackBonus != d.ProficiencyBonus+2) {
			t.Errorf("cleric spellcasting = %+v, want the cleric's own numbers", sc)
		}
	}
	if len(d.GrantedSpells) != 1 || d.GrantedSpells[0].Spell.Key != "spell:fire-bolt" {
		t.Fatalf("granted spells = %+v, want the fire bolt of the trait alone", d.GrantedSpells)
	}
	if g := d.GrantedSpells[0]; g.Source != highElfCantrip || !g.AtWill || g.Ability != INT || g.AttackBonus != attack || g.SaveDC != dc {
		t.Errorf("grant = %+v, want at will, Intelligence, +%d and DC %d from %s", g, attack, dc, highElfCantrip)
	}
}
