package characters

import (
	"errors"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// typedAttack is the attack the fight reads from a basic sheet the master typed by hand.
func typedAttack(t *testing.T, name string, rangeFt, longFt int32) link.Attack {
	t.Helper()
	d := basicDerived(loadRules(t), &charactersv1.BasicSheet{Attacks: []*charactersv1.BasicAttack{{
		Name: name, DamageDiceCount: 1, DamageDiceSides: 8, DamageType: charactersv1.DamageType_DAMAGE_TYPE_PIERCING,
		RangeFt: rangeFt, LongRangeFt: longFt,
	}}})
	return combatAttack(d.Attacks[0])
}

// A reach is not a range (SRD 5.1): 10 ft with no long range is a melee attack at 10 ft, so no enemy beside the attacker
// spoils it.
func TestAnAttackOf10FtWithNoLongRangeIsMelee(t *testing.T) {
	t.Parallel()
	a := typedAttack(t, "Alabarda", 10, 0)
	if !a.Melee || a.LongRangeFt != 0 || reach.AttackMelee(a) != 10 || a.ReachFt != 10 {
		t.Fatalf("attack = %+v, want melee with a 10 ft reach", a)
	}
	mode := combat.AttackMode(combat.AttackScene{Ranged: !a.Melee, DistanceKnown: true, DistanceFt: 10, ReachFt: a.RangeFt, HostileNearAttacker: true})
	if len(mode.Sources) != 0 {
		t.Errorf("sources = %v, want none", mode.Sources)
	}
	if short := typedAttack(t, "Espada", 0, 0); !short.Melee || reach.AttackMelee(short) != 5 {
		t.Errorf("attack with no range = %+v, want melee at 5 ft", short)
	}
}

// 18 m and 45 m (60 and 150 ft): a ranged attack, with disadvantage past 18 m and none up to it.
func TestATypedLongRangeGivesDisadvantagePastTheNormalRange(t *testing.T) {
	t.Parallel()
	a := typedAttack(t, "Arco", 60, 150)
	if a.Melee || a.RangeFt != 60 || a.LongRangeFt != 150 || reach.Attack(a, false) != 150 {
		t.Fatalf("attack = %+v, want ranged 60/150 ft", a)
	}
	for _, tc := range []struct {
		distFt, sources int
	}{{60, 0}, {65, 1}} {
		mode := combat.AttackMode(combat.AttackScene{Ranged: !a.Melee, DistanceKnown: true, DistanceFt: tc.distFt, ReachFt: a.RangeFt, LongRangeFt: a.LongRangeFt})
		if len(mode.Sources) != tc.sources {
			t.Errorf("at %d ft: sources = %v, want %d", tc.distFt, mode.Sources, tc.sources)
		}
	}
}

// A longbow (45 m / 180 m) reaches a target 18 m away with no disadvantage.
func TestATypedLongbowReaches18Meters(t *testing.T) {
	t.Parallel()
	a := typedAttack(t, "Arco longo", 150, 600)
	if a.Melee || reach.Attack(a, false) < 60 || a.RangeFt < 60 {
		t.Errorf("attack = %+v, want a ranged attack that reaches 60 ft within its normal range", a)
	}
}

// The stat block's long range is what a sheet without one reads, and a long range typed on the sheet wins.
func TestTheSheetsLongRangeWinsOverTheStatBlock(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ typed, want int32 }{{0, 320}, {200, 200}} {
		d := basicDerived(loadRules(t), &charactersv1.BasicSheet{MonsterKey: "monster:goblin", Attacks: []*charactersv1.BasicAttack{{
			Name: "Arco curto", DamageDiceCount: 1, DamageDiceSides: 6, DamageType: charactersv1.DamageType_DAMAGE_TYPE_PIERCING,
			RangeFt: 80, LongRangeFt: tc.typed,
		}}})
		if a := d.Attacks[0]; a.Melee || a.LongRangeFt != int(tc.want) {
			t.Errorf("typed %d: attack = %+v, want ranged with a long range of %d", tc.typed, a, tc.want)
		}
	}
}

// A creature's ranged attack is copied to the sheet with its long range.
func TestNpcSheetKeepsTheLongRange(t *testing.T) {
	t.Parallel()
	sheet, err := npcSheetFromCreature(loadRules(t), "monster:goblin")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range sheet.GetAttacks() {
		if a.GetName() == "Arco curto" {
			if a.GetRangeFt() != 80 || a.GetLongRangeFt() != 320 {
				t.Errorf("shortbow = %v, want 80/320 ft", a)
			}
			return
		}
	}
	t.Fatalf("no shortbow in %v", sheet.GetAttacks())
}

// A long range needs a normal range over 5 ft, is not under it and is at most 600 ft.
func TestCheckAttackChecksTheLongRange(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		normal, long int32
		ok           bool
	}{
		{0, 0, true},
		{150, 600, true},
		{10, 10, true},
		{0, 60, false},
		{5, 60, false},
		{60, 55, false},
		{60, 601, false},
		{60, -1, false},
	} {
		err := checkAttack(&charactersv1.BasicAttack{
			DamageDiceCount: 1, DamageDiceSides: 6, DamageType: charactersv1.DamageType_DAMAGE_TYPE_PIERCING, RangeFt: tc.normal, LongRangeFt: tc.long,
		}, "sheet.basic.attacks[0]")
		if tc.ok != (err == nil) {
			t.Errorf("%d/%d: err = %v, want ok = %v", tc.normal, tc.long, err, tc.ok)
		}
		var fe *fieldError
		if err != nil && (!errors.As(err, &fe) || fe.field != "sheet.basic.attacks[0].long_range_ft") {
			t.Errorf("%d/%d: err = %v, want it on long_range_ft", tc.normal, tc.long, err)
		}
	}
}
