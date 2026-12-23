package characters

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A table cantrip that is a melee weapon attack: what the master's body is refused for, and the lines it gives the
// sheet. Every name is invented.

const (
	claws    = "Garras de Cinza"
	emberKey = "spell:lamina-de-brasa@mesa"
	boneKey  = "spell:frio-nos-ossos@mesa"
)

// weaponCantrip is a level 0 spell of one action on one creature that is a weapon attack.
func weaponCantrip(name string, rng *rulesv1.TableSpellRange, w *rulesv1.TableSpellWeaponAttack) *rulesv1.TableSpell {
	s := testSpell(name, "class:wizard")
	s.Level, s.Attack, s.Damage, s.Range, s.WeaponAttack = 0, "", nil, rng, w
	return s
}

func emberBlade() *rulesv1.TableSpell {
	return weaponCantrip("Lâmina de Brasa", &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_TOUCH}, &rulesv1.TableSpellWeaponAttack{
		Hit: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"},
		Second: &rulesv1.TableSpellSecondCreature{WithinFt: 5, Damage: &rulesv1.TableSpellTierDamage{
			DamageTypeKey: "damage-type:fire", PerTier: "1d8", AddsModifier: true,
		}},
	})
}

func boneChill() *rulesv1.TableSpell {
	return weaponCantrip("Frio nos Ossos", &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED, DistanceFt: 10}, &rulesv1.TableSpellWeaponAttack{
		Hit:    &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:cold", Dice: "1d6", PerTier: "1d6"},
		OnMove: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:cold", PerTier: "1d8"},
	})
}

func TestAWeaponAttackCantripThatIsWrongIsRefusedAtItsField(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	master := h.newUser("Samuel")
	campaign := h.newCampaign(master, "Mirathel")
	master.addEntry(t, campaign, emberBlade())
	master.addEntry(t, campaign, boneChill())

	type sp = rulesv1.TableSpell
	dmg := func(s *sp) *rulesv1.TableSpellTierDamage { return s.WeaponAttack.Second.Damage }
	for i, tc := range []struct {
		name, field string
		mutate      func(*sp)
	}{
		{"nothing added", "weapon_attack", func(s *sp) { s.WeaponAttack = &rulesv1.TableSpellWeaponAttack{} }},
		{"a leveled spell", "level", func(s *sp) { s.Level = 1 }},
		{"a bonus action", "casting_time.unit", func(s *sp) { s.CastingTime.Unit = rulesv1.CastingTimeUnit_CASTING_TIME_UNIT_BONUS_ACTION }},
		{"several creatures", "target.kind", func(s *sp) {
			s.Target = &rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURES, Count: 2}
		}},
		{"a range of sight", "range.kind", func(s *sp) { s.Range = &rulesv1.TableSpellRange{Kind: rulesv1.SpellRangeKind_SPELL_RANGE_KIND_SIGHT} }},
		{"a spell attack", "weapon_attack", func(s *sp) { s.Attack = "melee" }},
		{"a save", "weapon_attack", func(s *sp) {
			s.Save = &rulesv1.SpellSave{Ability: rulesv1.Ability_ABILITY_DEXTERITY, OnSuccess: rulesv1.SpellSaveSuccess_SPELL_SAVE_SUCCESS_NONE}
		}},
		{"damage", "weapon_attack", func(s *sp) {
			s.Damage = []*rulesv1.TableSpellDamage{{DamageTypeKey: "damage-type:force", Dice: "1d6"}}
		}},
		{"healing", "weapon_attack", func(s *sp) { s.Heal = &rulesv1.TableSpellHeal{Dice: "1d8"} }},
		{"an effect", "weapon_attack", func(s *sp) { s.Effect = &rulesv1.TableSpellEffect{} }},
		{"an area kept", "weapon_attack", func(s *sp) { s.Zone = &rulesv1.TableSpellZone{} }},
		{"a summon", "weapon_attack", func(s *sp) { s.Summon = &rulesv1.TableSummon{} }},
		{"an unknown type", "weapon_attack.hit.damage_type_key", func(s *sp) { s.WeaponAttack.Hit.DamageTypeKey = "damage-type:nada" }},
		{"dice with a bonus", "weapon_attack.hit.dice", func(s *sp) { s.WeaponAttack.Hit.Dice = "1d8+1" }},
		{"no dice at all", "weapon_attack.hit.per_tier", func(s *sp) { s.WeaponAttack.Hit.PerTier = "" }},
		{"another die by tier", "weapon_attack.hit.per_tier", func(s *sp) { s.WeaponAttack.Hit.Dice = "1d6" }},
		{"a modifier on the hit", "weapon_attack.hit.adds_modifier", func(s *sp) { s.WeaponAttack.Hit.AddsModifier = true }},
		{"a modifier on the move", "weapon_attack.on_move.adds_modifier", func(s *sp) {
			s.WeaponAttack.OnMove = &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:cold", PerTier: "1d8", AddsModifier: true}
		}},
		{"second dice", "weapon_attack.second.damage.dice", func(s *sp) { dmg(s).Dice = "d" }},
		{"second without damage", "weapon_attack.second.damage.damage_type_key", func(s *sp) { s.WeaponAttack.Second.Damage = nil }},
		{"no distance", "weapon_attack.second.within_ft", func(s *sp) { s.WeaponAttack.Second.WithinFt = 0 }},
		{"too far", "weapon_attack.second.within_ft", func(s *sp) { s.WeaponAttack.Second.WithinFt = 35 }},
		{"off the squares", "weapon_attack.second.within_ft", func(s *sp) { s.WeaponAttack.Second.WithinFt = 12 }},
	} {
		s := proto.CloneOf(emberBlade())
		s.NamePt = "Recusada " + string(rune('A'+i))
		tc.mutate(s)
		_, err := master.table.CreateTableEntry(t.Context(), connect.NewRequest(createReq(campaign, s)))
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: error = %v, want invalid_argument at table_spell.%s", tc.name, err, tc.field)
			continue
		}
		vs := violationsOfErr(t, err)
		if !slices.ContainsFunc(vs, func(v *rulesv1.TableContentViolation) bool { return v.GetField() == "table_spell."+tc.field }) {
			t.Errorf("%s: violations = %v, want one at table_spell.%s", tc.name, vs, tc.field)
		}
	}
}

// cantripTable is a campaign with the two cantrips and a race whose claws are a melee pseudo_weapon, next to a
// natural_attack that no cantrip is made with.
type cantripTable struct {
	master   *user
	campaign string
	race     string
}

func newCantripTable(t *testing.T) cantripTable {
	t.Helper()
	h := newHarness(t)
	ct := cantripTable{master: h.newUser("Samuel")}
	ct.campaign = h.newCampaign(ct.master, "Mirathel")
	ct.master.addEntry(t, ct.campaign, emberBlade())
	ct.master.addEntry(t, ct.campaign, boneChill())
	race := testRace("Povo das Cinzas")
	race.Traits[0].Effects = []*rulesv1.TableEffect{
		{Type: "pseudo_weapon", AttackName: claws, Weapon: "melee", DamageDice: "1d4", DamageType: "damage-type:slashing", Ability: "str"},
		{Type: "natural_attack", AttackName: "Mordida de Cinza", DamageDice: "1d4", DamageType: "damage-type:piercing", Ability: "str"},
	}
	ct.race = ct.master.addEntry(t, ct.campaign, race).GetKey()
	return ct
}

// lines creates an NPC of the class and level with the gear and both cantrips and returns its attack lines. An NPC
// may leave choices open, so the sheet carries only what the lines read.
func (ct cantripTable) lines(t *testing.T, name, class string, level int32, weapons, carried []string) []*rulesv1.Attack {
	t.Helper()
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores:  &rulesv1.AbilityScores{Strength: 16, Dexterity: 14, Constitution: 13, Intelligence: 16, Wisdom: 10, Charisma: 8},
		RaceKey:     ct.race,
		Classes:     []*charactersv1.ClassLevel{{ClassKey: class, Level: level}},
		WeaponKeys:  weapons,
		CarriedKeys: carried,
		CantripKeys: []string{emberKey, boneKey},
	}}}
	c := ct.master.create(t, ct.campaign, charactersv1.CharacterKind_CHARACTER_KIND_ENEMY, name, sheet)
	return ct.master.get(t, ct.campaign, c.GetId()).GetDerived().GetAttacks()
}

func lineOf(t *testing.T, lines []*rulesv1.Attack, key string) *rulesv1.Attack {
	t.Helper()
	i := slices.IndexFunc(lines, func(a *rulesv1.Attack) bool { return a.GetKey() == key })
	if i < 0 {
		t.Fatalf("no line %q among %v", key, lines)
	}
	return lines[i]
}

var cantripGear = []string{"equipment:dagger", "equipment:longsword", "equipment:glaive", "equipment:shortbow", "equipment:handaxe"}

// The rows: one for each melee weapon with a line and for the melee pseudo_weapon, each the weapon's line with the
// spell's facts; the reach is the shorter of the spell's and the weapon's. None for a bow, a carried weapon, the
// unarmed strike or a natural attack.
func TestAWeaponAttackCantripAddsARowForEachMeleeWeapon(t *testing.T) {
	t.Parallel()
	ct := newCantripTable(t)
	lines := ct.lines(t, "Ilva", "class:wizard", 5, cantripGear, []string{"equipment:handaxe"})
	i := slices.IndexFunc(lines, func(a *rulesv1.Attack) bool { return a.GetNamePt() == claws })
	if i < 0 {
		t.Fatalf("no line of the claws among %v", lines)
	}
	pseudo := lines[i].GetKey()
	weapons := []string{"equipment:dagger", "equipment:longsword", "equipment:glaive", pseudo}

	var want []string
	for _, spell := range []string{emberKey, boneKey} {
		for _, w := range weapons {
			want = append(want, spell+"@"+w)
		}
	}
	var got []string
	for _, a := range lines {
		if a.GetCastSpellKey() != "" {
			got = append(got, a.GetKey())
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("cantrip rows = %v, want %v", got, want)
	}

	checkCantripRows(t, lines, weapons)
}

// checkCantripRows checks each row of the two cantrips against its weapon's line.
func checkCantripRows(t *testing.T, lines []*rulesv1.Attack, weapons []string) {
	t.Helper()
	for _, tc := range []struct {
		spell, spellName, adds string
		reach                  map[string]int32
	}{
		{emberKey, "Lâmina de Brasa", "+1d8 trovejante no acerto; outra criatura a até 1,5 m: 1d8 + 3 de fogo", map[string]int32{"equipment:glaive": 5}},
		{boneKey, "Frio nos Ossos", "+2d6 de frio no acerto; 1d8 de frio se o alvo se mover", map[string]int32{"equipment:glaive": 10}},
	} {
		for _, w := range weapons {
			weapon, row := lineOf(t, lines, w), lineOf(t, lines, tc.spell+"@"+w)
			expect := proto.CloneOf(weapon)
			expect.Key, expect.Name, expect.NamePt = row.GetKey(), row.GetName(), tc.spellName+" com "+weapon.GetNamePt()
			expect.CastSpellKey, expect.WeaponKey, expect.CastAddsPt = tc.spell, w, tc.adds
			expect.RangeFt, expect.LongRangeFt, expect.Thrown = 5, 0, false
			if ft, ok := tc.reach[w]; ok {
				expect.RangeFt = ft
			}
			if !proto.Equal(row, expect) {
				t.Errorf("%s with %s = %v, want %v", tc.spellName, w, row, expect)
			}
		}
	}
}

// What the spell adds grows with the character's level, by the cantrip tiers.
func TestAWeaponAttackCantripsAdditionsGrowByTier(t *testing.T) {
	t.Parallel()
	ct := newCantripTable(t)
	for _, tc := range []struct {
		level       int32
		ember, bone string
	}{
		{1, "outra criatura a até 1,5 m: 3 de fogo", "+1d6 de frio no acerto"},
		{4, "outra criatura a até 1,5 m: 3 de fogo", "+1d6 de frio no acerto"},
		{5, "+1d8 trovejante no acerto; outra criatura a até 1,5 m: 1d8 + 3 de fogo", "+2d6 de frio no acerto; 1d8 de frio se o alvo se mover"},
		{11, "+2d8 trovejante no acerto; outra criatura a até 1,5 m: 2d8 + 3 de fogo", "+3d6 de frio no acerto; 2d8 de frio se o alvo se mover"},
	} {
		lines := ct.lines(t, "Ilva", "class:wizard", tc.level, []string{"equipment:dagger"}, nil)
		if got := lineOf(t, lines, emberKey+"@equipment:dagger").GetCastAddsPt(); got != tc.ember {
			t.Errorf("level %d: Lâmina de Brasa adds %q, want %q", tc.level, got, tc.ember)
		}
		if got := lineOf(t, lines, boneKey+"@equipment:dagger").GetCastAddsPt(); got != tc.bone {
			t.Errorf("level %d: Frio nos Ossos adds %q, want %q", tc.level, got, tc.bone)
		}
	}
}

// A character no class of which casts has no row (the wizard of the same gear is the positive control).
func TestOnlyACasterHasTheWeaponAttackRows(t *testing.T) {
	t.Parallel()
	ct := newCantripTable(t)
	gear := []string{"equipment:dagger"}
	lineOf(t, ct.lines(t, "Ilva", "class:wizard", 1, gear, nil), emberKey+"@equipment:dagger")
	for _, a := range ct.lines(t, "Bram", "class:fighter", 1, gear, nil) {
		if a.GetCastSpellKey() != "" {
			t.Errorf("a fighter has the cantrip row %v", a)
		}
	}
}
