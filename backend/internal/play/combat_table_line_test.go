package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The line filter of weapon_rule and extra_damage (TableEffect.line) and the long range of a feature's
// attack line (TableEffect.long_range_ft), in a combat. Every name is invented.

const (
	sparkName    = "Lançador de Faíscas"
	gauntletName = "Manoplas do Trovão"
)

func sparkLine(name string) *rulesv1.TableEffect {
	return &rulesv1.TableEffect{Type: "pseudo_weapon", AttackName: name, Weapon: "ranged", DamageDice: "1d6", DamageType: "damage-type:force", Ability: "cha", RangeFt: 60}
}

// The extra damage goes with the line it names: offered on that line's hit, listed off with its reason on
// the hit of another line of the same kind.
func TestExtraDamageWithALineIsOfferedOnThatLineAlone(t *testing.T) {
	t.Parallel()
	r := newStanceRigOf(t, []*rulesv1.TableEffect{
		sparkLine(sparkName), sparkLine("Atirador de Brasas"),
		{Type: "extra_damage", Applies: "any_target", Dice: "1", DiceSides: 6, DamageType: "damage-type:lightning", Line: "lancador DE faiscas"},
	}, abilities(10, 13, 14, 10, 16))
	d := r.derived(t)
	other, spark := attackLine(t, d, "Atirador de Brasas"), attackLine(t, d, sparkName)

	e := r.a.get(t, r.a.master)
	res := r.a.mustAttack(t, r.a.caio, e, "Toren", other.GetKey(), "Goblin", disadvantage(19))
	part := partOf(res.GetPendingDamage().GetParts(), r.feature)
	if part == nil || part.GetAvailable() || part.GetReasonPt() != "Só vale com "+sparkName {
		t.Fatalf("the extra on the other line = %v, want it listed and off (Só vale com %s)", part, sparkName)
	}
	r.a.h.roller.queue(1)
	r.a.mustDamage(t, r.a.caio, e, res.GetPendingDamage().GetId(), inAppDamage)

	res = r.a.mustAttack(t, r.a.caio, e, "Toren", spark.GetKey(), "Goblin", disadvantage(19))
	if part = partOf(res.GetPendingDamage().GetParts(), r.feature); part == nil || !part.GetAvailable() {
		t.Errorf("the extra on the named line = %v, want it offered", part)
	}
}

// lineRig is a fight with a Toren who carries the longsword and a table weapon, with the effects that the
// key of that weapon gives.
func lineRig(t *testing.T, effects func(weaponKey string) []*rulesv1.TableEffect) *stanceRig {
	t.Helper()
	r := &stanceRig{}
	r.a = newArmedWith(t, func(a *armed) {
		create := func(req *rulesv1.CreateTableEntryRequest) *rulesv1.TableEntry {
			req.CampaignId = a.campaignID
			res, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(req))
			if err != nil {
				t.Fatalf("CreateTableEntry() error = %v", err)
			}
			return res.Msg.GetEntry()
		}
		weapon := create(&rulesv1.CreateTableEntryRequest{Body: &rulesv1.CreateTableEntryRequest_TableWeapon{TableWeapon: &rulesv1.TableWeapon{
			NamePt: "Florete de Teste", DescPt: []string{"Uma lâmina de teste."}, Category: rulesv1.WeaponCategory_WEAPON_CATEGORY_MARTIAL,
			Damage: "1d8", DamageType: "damage-type:piercing", WeightOz: 32, PriceCp: 100,
		}}}).GetKey()
		entry := create(&rulesv1.CreateTableEntryRequest{Body: &rulesv1.CreateTableEntryRequest_TableSubclass{TableSubclass: &rulesv1.TableSubclass{
			NamePt: "Guardião de Teste", ClassKey: "class:fighter", DescPt: []string{"Uma postura firme."},
			Levels: []*rulesv1.TableSubclassLevel{{Level: 3, Features: []*rulesv1.TableFeature{{NamePt: "Postura Firme", DescPt: []string{"Fique firme."}, Effects: effects(weapon)}}}},
		}}})
		a.toren = a.caio.heroWith(t, a.campaignID, "Toren", classLevel("class:fighter", 5, entry.GetKey()),
			abilities(10, 13, 14, 10, 16), []string{longsword, weapon}, nil, []string{"feature:fighter-fighting-style-defense"})
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
	})
	return r
}

// A weapon rule with a line changes that line alone: a pseudo_weapon by name, a weapon of the SRD and one
// of the table by key; a line its weapon filter does not choose is not changed.
func TestAWeaponRuleWithALineChangesThatLineAlone(t *testing.T) {
	t.Parallel()
	rule := func(filter, line string, bonus int32) *rulesv1.TableEffect {
		return &rulesv1.TableEffect{Type: "weapon_rule", Weapon: filter, AttackBonus: bonus, Line: line}
	}
	r := lineRig(t, func(weaponKey string) []*rulesv1.TableEffect {
		return []*rulesv1.TableEffect{
			sparkLine(sparkName), sparkLine("Atirador de Brasas"),
			rule("any", sparkName, 1), rule("any", longsword, 2), rule("any", weaponKey, 3), rule("melee", "Atirador de Brasas", 5),
		}
	})
	d := r.derived(t)
	// Proficiency +3; Strength +0 for the swords and Charisma +3 for the launchers.
	for name, want := range map[string]int32{sparkName: 7, "Atirador de Brasas": 6, "Espada longa": 5, "Florete de Teste": 6} {
		if got := attackLine(t, d, name).GetAttackBonus(); got != want {
			t.Errorf("%s: attack bonus = %d, want %d", name, got, want)
		}
	}
}

// moveGoblin puts the goblin the given squares east of Toren.
func (r *stanceRig) moveGoblin(t *testing.T, squares int) {
	t.Helper()
	if _, err := r.a.h.pool.Exec(t.Context(), `UPDATE combatants SET grid_col = $1, grid_row = 3 WHERE id = $2`, 3+squares, r.a.id(t, "Goblin")); err != nil {
		t.Fatalf("move the goblin: %v", err)
	}
}

// rangeCase is one distance from the attacker and how the attack with the line is rolled there.
type rangeCase struct {
	name    string
	squares int
	roll    func(int32) func(*playv1.RollAttackRequest)
	out     bool
}

func rangeCases(t *testing.T, effect *rulesv1.TableEffect, name string, normal int32, cases []rangeCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newStanceRigOf(t, []*rulesv1.TableEffect{effect}, abilities(10, 13, 14, 10, 16))
			line := attackLine(t, r.derived(t), name)
			if line.GetRangeFt() != normal || line.GetLongRangeFt() != 60 {
				t.Fatalf("sheet line = %v, want %d/60 ft", line, normal)
			}
			r.moveGoblin(t, tc.squares)
			e := r.a.get(t, r.a.master)
			if tc.out {
				_, err := r.a.attack(t, r.a.caio, e, "Toren", line.GetKey(), "Goblin", d20(9))
				wantBlockedBy(t, tc.name, err, blockedOutOfReach)
				return
			}
			// A roll of the wrong number of d20 is refused: one for a normal attack, two with disadvantage.
			res := r.a.mustAttack(t, r.a.caio, e, "Toren", line.GetKey(), "Goblin", tc.roll(1))
			if got, want := res.GetRoll().GetD20().GetTotal(), 1+line.GetAttackBonus(); got != want {
				t.Errorf("total = %d, want %d", got, want)
			}
		})
	}
}

func TestAPseudoWeaponWithALongRangeIsRolledAsAWeaponAtRange(t *testing.T) {
	t.Parallel()
	effect := sparkLine(sparkName)
	effect.RangeFt, effect.LongRangeFt = 30, 60
	rangeCases(t, effect, sparkName, 30, []rangeCase{
		{"within the range", 6, d20, false},
		{"between the ranges", 8, disadvantage, false},
		{"at the long range", 12, disadvantage, false},
		{"beyond the long range", 13, nil, true},
	})
}

func TestANaturalAttackWithARangeIsThrownBeyondItsReach(t *testing.T) {
	t.Parallel()
	effect := &rulesv1.TableEffect{Type: "natural_attack", AttackName: gauntletName, DamageDice: "1d6", DamageType: "damage-type:thunder", Ability: "str", RangeFt: 20, LongRangeFt: 60}
	rangeCases(t, effect, gauntletName, 20, []rangeCase{
		{"in melee", 1, d20, false},
		{"thrown within the range", 4, d20, false},
		{"thrown between the ranges", 8, disadvantage, false},
		{"beyond the long range", 13, nil, true},
	})
}
