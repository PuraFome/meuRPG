package combat

import "testing"

func TestLifeMagicNoEffect(t *testing.T) {
	t.Parallel()
	for _, spell := range []string{"spell:cure-wounds", "spell:healing-word", "spell:mass-cure-wounds", "spell:mass-healing-word", "spell:prayer-of-healing", "spell:heal", "spell:mass-heal", "spell:spare-the-dying", SpellBlight} {
		for typ, want := range map[string]bool{"undead": true, "construct": true, "plant": false, "humanoid": false, "beast": false, "": false} {
			if got := LifeMagicNoEffect(spell, typ); got != want {
				t.Errorf("LifeMagicNoEffect(%q, %q) = %v, want %v", spell, typ, got, want)
			}
		}
	}
	for _, spell := range []string{"spell:regenerate", "spell:fireball", ""} {
		for _, typ := range []string{"undead", "construct"} {
			if LifeMagicNoEffect(spell, typ) {
				t.Errorf("LifeMagicNoEffect(%q, %q) = true, want false: the spell is not in the table", spell, typ)
			}
		}
	}
}

func TestBlightSaveModeIsDisadvantageForAPlantOnly(t *testing.T) {
	t.Parallel()
	for typ, want := range map[string]RollMode{"plant": ModeDisadvantage, "undead": ModeNormal, "humanoid": ModeNormal, "": ModeNormal} {
		if got := BlightSaveMode(typ); got != want {
			t.Errorf("BlightSaveMode(%q) = %v, want %v", typ, got, want)
		}
	}
}

func TestMaxRoll(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ count, sides, bonus, want int }{{8, 8, 0, 64}, {13, 8, 0, 104}, {1, 8, 3, 11}, {0, 0, 5, 5}} {
		if got := MaxRoll(tc.count, tc.sides, tc.bonus); got != tc.want {
			t.Errorf("MaxRoll(%d, %d, %d) = %d, want %d", tc.count, tc.sides, tc.bonus, got, tc.want)
		}
	}
}

func TestSaveModeListsTheTypeSourceOfASpellThatKeysOnIt(t *testing.T) {
	t.Parallel()
	got := SaveMode(SaveScene{Ability: "con", TypeMode: ModeDisadvantage, CreatureType: "plant"})
	if len(got) != 1 || got[0] != (Source{Kind: SourceTargetCreatureType, Effect: ModeDisadvantage, Condition: "plant"}) {
		t.Errorf("SaveMode with a plant = %+v, want the one source of the type", got)
	}
	if got := SaveMode(SaveScene{Ability: "con"}); len(got) != 0 {
		t.Errorf("SaveMode with no type rule = %+v, want none", got)
	}
	if got := SaveMode(SaveScene{Ability: "con", Check: true, TypeMode: ModeDisadvantage, CreatureType: "plant"}); len(got) != 0 {
		t.Errorf("SaveMode of a check = %+v, want none: a check is not a save", got)
	}
}

func TestSpellTypeRuleReadsTheTable(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		spell, typ string
		deaf       bool
		want       TypeRule
	}{
		{SpellBlight, "undead", false, TypeRule{NoEffect: true, Cause: CauseUndeadConstruct, CreatureType: "undead"}},
		{SpellBlight, "construct", false, TypeRule{NoEffect: true, Cause: CauseUndeadConstruct, CreatureType: "construct"}},
		{SpellBlight, "plant", false, TypeRule{Mode: ModeDisadvantage, CreatureType: "plant", Plant: true}},
		{SpellBlight, "humanoid", false, TypeRule{CreatureType: "humanoid"}},
		{SpellBlight, "", false, TypeRule{}},
		{"spell:fireball", "plant", false, TypeRule{}},
		{"spell:fireball", "undead", false, TypeRule{}},
		{"spell:regenerate", "undead", false, TypeRule{}},
		{"spell:cure-wounds", "undead", false, TypeRule{NoEffect: true, Cause: CauseUndeadConstruct, CreatureType: "undead"}},
		{"spell:cure-wounds", "plant", false, TypeRule{CreatureType: "plant"}},
		{"spell:command", "undead", false, TypeRule{NoEffect: true, Cause: CauseUndead, CreatureType: "undead"}},
		{"spell:command", "construct", false, TypeRule{CreatureType: "construct"}},
		{"spell:command", "humanoid", false, TypeRule{CreatureType: "humanoid"}},
		{"spell:command", "", false, TypeRule{}},
		{"spell:vicious-mockery", "humanoid", true, TypeRule{NoEffect: true, Cause: CauseCannotHear, CreatureType: "humanoid"}},
		{"spell:vicious-mockery", "humanoid", false, TypeRule{CreatureType: "humanoid"}},
		{"spell:fireball", "humanoid", true, TypeRule{}},
		{"spell:command", "humanoid", true, TypeRule{CreatureType: "humanoid"}},
	} {
		if got := SpellTypeRule(tc.spell, tc.typ, tc.deaf); got != tc.want {
			t.Errorf("SpellTypeRule(%q, %q) = %+v, want %+v", tc.spell, tc.typ, got, tc.want)
		}
	}
}
