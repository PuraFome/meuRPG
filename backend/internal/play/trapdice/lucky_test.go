package trapdice

import (
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/rollmarks"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The halfling's Lucky on the saving throw of a trap (SRD 5.1, Halfling): the arithmetic.

// luckyStatue is a trap that asks every creature caught for a Dexterity saving throw (DC 12) and
// burns the ones that fail for 2d6 fire; a pass avoids it.
func luckyStatue(targets rulesv1.TrapTargets) *rulesv1.TrapEffect {
	return &rulesv1.TrapEffect{
		Save: &rulesv1.TrapSaveEffect{
			Ability: rulesv1.Ability_ABILITY_DEXTERITY, Dc: 12, AppliesTo: rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT,
			OnFail: &rulesv1.TrapOnFail{Damage: []*rulesv1.TrapDamage{{Dice: "2d6", DamageTypeKey: "damage-type:fire"}}},
			OnPass: rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE,
		},
		Targets: targets,
	}
}

// wantTrapLucky checks the d20 the app rolled again on a trap's save.
func wantTrapLucky(t *testing.T, sv SaveRoll, index, to int32) {
	t.Helper()
	if sv.Lucky == nil || *sv.Lucky != (rollmarks.Reroll{Index: index, From: 1, To: to}) {
		t.Errorf("the save's reroll = %+v, want die %d from 1 to %d", sv.Lucky, index, to)
	}
}

// resolveLuckyStatue fires luckyStatue at one target with the faces given, and wants every face used.
func resolveLuckyStatue(t *testing.T, target Target, faces ...int) Outcome {
	t.Helper()
	s := &scripted{faces: faces}
	out, err := Resolve(luckyStatue(rulesv1.TrapTargets_TRAP_TARGETS_MANUAL), []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if len(s.faces) != 0 {
		t.Errorf("faces left = %v, want none", s.faces)
	}
	if len(out) != 1 || len(out[0].Saves) != 1 {
		t.Fatalf("Resolve() = %+v, want one save", out)
	}
	return out[0]
}

// A lucky target's 1 is rolled again (15): 15 + 2 = 17 passes against 12, and nothing burns.
func TestLuckyAuto_Trap_RerollsTheOne(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "pipo", Save: 2, SaveKnown: true, Lucky: true}, 1, 15)
	sv := o.Saves[0]
	if sv.D20 != 15 || sv.Total != 17 || !sv.Saved || sv.Other != 0 || len(o.Damages) != 0 {
		t.Errorf("the save = %+v, damages %v; want 15 + 2 = 17, passed, nothing burnt", sv, o.Damages)
	}
	wantTrapLucky(t, sv, 0, 15)
}

// A target that is not lucky keeps its 1: it fails, and the next faces are the fire (3 + 4).
func TestLuckyAuto_Trap_NotLucky(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "toren", Save: 2, SaveKnown: true}, 1, 3, 4)
	sv := o.Saves[0]
	if sv.D20 != 1 || sv.Saved || sv.Lucky != nil || len(o.Damages) != 1 || o.Damages[0].Amount != 7 {
		t.Errorf("the save = %+v, damages %+v; want the 1 kept, failed, 7 fire", sv, o.Damages)
	}
}

// With advantage, 1 and 13: only the 1 is rolled again (17), and the die that counts is picked again
// from 17 and 13: the 17, the first.
func TestLuckyAuto_Trap_Advantage(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "pipo", Save: 2, SaveKnown: true, Lucky: true, SaveMode: combat.ModeAdvantage}, 1, 13, 17)
	sv := o.Saves[0]
	if sv.D20 != 17 || sv.Other != 13 || sv.Counted != 0 || sv.Total != 19 || !sv.Saved {
		t.Errorf("the save = %+v, want 17 and 13 with the 17 counted (19)", sv)
	}
	wantTrapLucky(t, sv, 0, 17)
}

// With disadvantage, 13 and 1: the second die is rolled again (6), and the lower of 13 and 6 counts:
// 6 + 2 = 8 fails, and the fire is 2 + 2.
func TestLuckyAuto_Trap_DisadvantageRerollsTheSecondDie(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "pipo", Save: 2, SaveKnown: true, Lucky: true, SaveMode: combat.ModeDisadvantage}, 13, 1, 6, 2, 2)
	sv := o.Saves[0]
	if sv.D20 != 6 || sv.Other != 13 || sv.Counted != 1 || sv.Total != 8 || sv.Saved || len(o.Damages) != 1 || o.Damages[0].Amount != 4 {
		t.Errorf("the save = %+v, damages %+v; want 13 and 6 with the 6 counted (8), failed, 4 fire", sv, o.Damages)
	}
	wantTrapLucky(t, sv, 1, 6)
}

// Both dice show a 1: the first is the one rolled again (14), and 14 counts with advantage (16 passes).
func TestLuckyAuto_Trap_TheFirstOfTwoOnes(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "pipo", Save: 2, SaveKnown: true, Lucky: true, SaveMode: combat.ModeAdvantage}, 1, 1, 14)
	sv := o.Saves[0]
	if sv.D20 != 14 || sv.Other != 1 || sv.Counted != 0 || sv.Total != 16 || !sv.Saved {
		t.Errorf("the save = %+v, want 14 and 1 with the 14 counted (16)", sv)
	}
	wantTrapLucky(t, sv, 0, 14)
}

// The new roll stands even when it is another 1: it is never rolled a third time, and the next
// faces are the fire (3 + 4).
func TestLuckyAuto_Trap_AnotherOneStands(t *testing.T) {
	t.Parallel()
	o := resolveLuckyStatue(t, Target{ID: "pipo", Save: 2, SaveKnown: true, Lucky: true}, 1, 1, 3, 4)
	sv := o.Saves[0]
	if sv.D20 != 1 || sv.Saved || len(o.Damages) != 1 || o.Damages[0].Amount != 7 {
		t.Errorf("the save = %+v, damages %+v; want the new 1, failed, 7 fire", sv, o.Damages)
	}
	wantTrapLucky(t, sv, 0, 1)
}

// The trap's attack roll is the trap's: its natural 1 misses and is never rolled again, while the
// lucky target's save of the same trap is.
func TestLuckyAuto_Trap_TheTrapsAttackIsNeverRerolled(t *testing.T) {
	t.Parallel()
	e := luckyStatue(rulesv1.TrapTargets_TRAP_TARGETS_MANUAL)
	e.Attack = &rulesv1.TrapAttack{Bonus: 5, Count: 1, Damage: &rulesv1.TrapDamage{Dice: "1d6", DamageTypeKey: "damage-type:piercing"}}
	s := &scripted{faces: []int{1, 1, 15}} // the dart's 1, the save's 1 and its reroll
	out, err := Resolve(e, []Target{{ID: "pipo", ArmorClass: 12, Save: 2, SaveKnown: true, Lucky: true}}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	o := out[0]
	if len(o.Attacks) != 1 || o.Attacks[0].D20 != 1 || o.Attacks[0].Hit || len(o.Saves) != 1 || o.Saves[0].D20 != 15 || len(s.faces) != 0 {
		t.Errorf("the firing = %+v, faces left %v; want the dart's 1 missing and the save's 1 rolled again to 15", o, s.faces)
	}
	wantTrapLucky(t, o.Saves[0], 0, 15)
}
