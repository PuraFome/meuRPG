package trapdice

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/rollmarks"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Characterization of Resolve beyond the arithmetic of trapdice_test.go: the modes
// of the d20, a save that fails without rolling, the lucky creature, the dice an effect adds
// to a save, and every place a die or a damage can fail. The dice are scripted, so the
// whole outcome of each case is compared to what it was before the function was split.

var errTrapDice = errors.New("the dice broke")

// failing is a scripted roller that fails on its n-th call (1 is the first d20 or the first
// damage roll); 0 never fails.
type failing struct {
	scripted
	n, calls int
}

func (f *failing) tick() error {
	f.calls++
	if f.n != 0 && f.calls == f.n {
		return errTrapDice
	}
	return nil
}

func (f *failing) d20() (int, error) {
	if err := f.tick(); err != nil {
		return 0, err
	}
	return f.scripted.d20()
}

func (f *failing) dice(e dice.Expr) (dice.Result, error) {
	if err := f.tick(); err != nil {
		return dice.Result{}, err
	}
	return f.scripted.dice(e)
}

func trapDmg(d, kind string) *rulesv1.TrapDamage {
	return &rulesv1.TrapDamage{Dice: d, DamageTypeKey: kind}
}

func TestTrapResolveModesAndSaves(t *testing.T) {
	t.Parallel()
	t.Run("an attack with advantage keeps the higher die and says the other and which came first", advantageKeepsTheHigherDie)
	t.Run("a save with disadvantage keeps the lower die", disadvantageKeepsTheLowerDie)
	t.Run("a creature that fails the save without rolling uses no die for it", autoFailUsesNoDie)
	t.Run("Evasion takes no damage on a passed save and half on a failed one, but not while incapacitated", evasionShares)
	t.Run("a lucky creature rolls its 1 again and the new die stands", luckyRollsAgain)
	t.Run("the dice an effect adds to the save are rolled when the caller gives a roller, and left alone when not", effectDiceOnTheSave)
	t.Run("the attacks wrap round the creatures and a pass of half rolls the failure's damage again", attacksWrapRound)
	t.Run("no creature caught rolls nothing", nobodyCaught)
}

const (
	modesPierce, modesPoison = "damage-type:piercing", "damage-type:poison"
	everyoneSaves            = rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT
)

func dexSave(applies rulesv1.TrapSaveApplies, pass rulesv1.TrapPassOutcome) *rulesv1.TrapSaveEffect {
	return &rulesv1.TrapSaveEffect{
		Ability: rulesv1.Ability_ABILITY_DEXTERITY, Dc: 12, AppliesTo: applies, OnPass: pass,
		OnFail: &rulesv1.TrapOnFail{Damage: []*rulesv1.TrapDamage{trapDmg("1d4", modesPoison)}, Condition: &rulesv1.TrapCondition{ConditionKey: "condition:poisoned"}},
	}
}

func advantageKeepsTheHigherDie(t *testing.T) {
	t.Parallel()
	s := &scripted{faces: []int{5, 17, 3}}
	target := Target{ID: "a", ArmorClass: 15, AttackMode: combat.ModeAdvantage}
	out, err := Resolve(&rulesv1.TrapEffect{Attack: &rulesv1.TrapAttack{Bonus: 2, Count: 1, Damage: trapDmg("1d6", modesPierce)}}, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []Outcome{{
		Target:  target,
		Attacks: []AttackRoll{{D20: 17, Bonus: 2, Total: 19, ArmorClass: 15, Hit: true, Other: 5, Counted: 1, Mode: combat.ModeAdvantage}},
		Damages: []DamageRoll{{Count: 1, Sides: 6, Faces: []int{3}, DamageType: modesPierce, RollTotal: 3, Amount: 3}},
	}}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("Resolve() = %+v, want %+v", out, want)
	}
}

func disadvantageKeepsTheLowerDie(t *testing.T) {
	t.Parallel()
	s := &scripted{faces: []int{15, 4, 2}}
	target := Target{ID: "a", Save: 1, SaveKnown: true, SaveMode: combat.ModeDisadvantage}
	out, err := Resolve(&rulesv1.TrapEffect{Save: dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []Outcome{{
		Target:     target,
		Saves:      []SaveRoll{{D20: 4, Bonus: 1, Total: 5, DC: 12, Known: true, Other: 15, Counted: 1, Mode: combat.ModeDisadvantage}},
		Damages:    []DamageRoll{{Count: 1, Sides: 4, Faces: []int{2}, DamageType: modesPoison, RollTotal: 2, Amount: 2}},
		Conditions: []string{"condition:poisoned"},
	}}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("Resolve() = %+v, want %+v", out, want)
	}
}

func autoFailUsesNoDie(t *testing.T) {
	t.Parallel()
	s := &scripted{faces: []int{6}}
	target := Target{ID: "a", Save: 3, SaveKnown: true, SaveAuto: true}
	out, err := Resolve(&rulesv1.TrapEffect{Save: dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_HALF)}, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []Outcome{{
		Target:     target,
		Saves:      []SaveRoll{{Bonus: 3, DC: 12, Known: true, Auto: true}},
		Damages:    []DamageRoll{{Count: 1, Sides: 4, Faces: []int{6}, DamageType: modesPoison, RollTotal: 6, Amount: 6}},
		Conditions: []string{"condition:poisoned"},
	}}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("Resolve() = %+v, want %+v", out, want)
	}
}

func evasionShares(t *testing.T) {
	t.Parallel()
	effect := &rulesv1.TrapEffect{Save: dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_HALF)}
	for _, tc := range []struct {
		name       string
		conditions []string
		d20, die   int
		amount     int
		half, none bool
	}{
		{"passed", nil, 15, 6, 0, false, true},
		{"failed", nil, 2, 6, 3, true, false},
		{"passed while incapacitated", []string{"condition:incapacitated"}, 15, 6, 3, true, false},
		{"failed while incapacitated", []string{"condition:incapacitated"}, 2, 6, 6, false, false},
	} {
		s := &scripted{faces: []int{tc.d20, tc.die}}
		target := Target{ID: "a", Save: 0, SaveKnown: true, Facts: combat.Creature{Evasion: true, Conditions: tc.conditions}}
		out, err := Resolve(effect, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
		if err != nil {
			t.Fatalf("%s: Resolve() error = %v", tc.name, err)
		}
		if tc.none {
			if len(out[0].Damages) != 0 {
				t.Errorf("%s: damages = %+v, want none", tc.name, out[0].Damages)
			}
			continue
		}
		if len(out[0].Damages) != 1 || out[0].Damages[0].Amount != tc.amount || out[0].Damages[0].Half != tc.half {
			t.Errorf("%s: damages = %+v, want one of %d (half %v)", tc.name, out[0].Damages, tc.amount, tc.half)
		}
	}
}

func luckyRollsAgain(t *testing.T) {
	t.Parallel()
	s := &scripted{faces: []int{1, 13}}
	target := Target{ID: "a", Save: 0, SaveKnown: true, Lucky: true}
	out, err := Resolve(&rulesv1.TrapEffect{Save: dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := []Outcome{{
		Target: target,
		Saves:  []SaveRoll{{D20: 13, Total: 13, DC: 12, Known: true, Saved: true, Lucky: &rollmarks.Reroll{Index: 0, From: 1, To: 13}}},
	}}
	if !reflect.DeepEqual(out, want) {
		t.Errorf("Resolve() = %+v, want %+v", out, want)
	}
}

func effectDiceOnTheSave(t *testing.T) {
	t.Parallel()
	blessing := []rollmarks.Die{{Key: "effect:bless", Faces: 4, Sign: 1}}
	rolled := []rollmarks.Die{{Key: "effect:bless", Faces: 4, Sign: 1, Face: 3}}
	target := Target{ID: "a", Save: 2, SaveKnown: true, SaveDice: blessing}
	effect := &rulesv1.TrapEffect{Save: dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}
	var asked []rollmarks.Die
	extra := func(dd []rollmarks.Die) ([]rollmarks.Die, int, error) {
		asked = dd
		return rolled, 3, nil
	}
	s := &scripted{faces: []int{8}}
	out, err := Resolve(effect, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, extra)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	want := SaveRoll{D20: 8, Bonus: 5, Total: 13, DC: 12, Known: true, Saved: true, Extra: rolled}
	if !reflect.DeepEqual(asked, blessing) || len(out[0].Saves) != 1 || !reflect.DeepEqual(out[0].Saves[0], want) {
		t.Errorf("save = %+v (asked %v), want %+v", out[0].Saves, asked, want)
	}
	s = &scripted{faces: []int{8, 2}} // 8 + 2 fails: the 1d4 of the failure
	out, err = Resolve(effect, []Target{target}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve(no roller) error = %v", err)
	}
	if want := (SaveRoll{D20: 8, Bonus: 2, Total: 10, DC: 12, Known: true}); len(out[0].Saves) != 1 || !reflect.DeepEqual(out[0].Saves[0], want) {
		t.Errorf("save with no roller = %+v, want %+v", out[0].Saves, want)
	}
}

func attacksWrapRound(t *testing.T) {
	t.Parallel()
	// Three darts at two creatures: dart 1 at a (hit, 1d6: 4), dart 2 at b (miss), dart 3 at a
	// (hit, 1d6: 2). The save is asked once of each: a passes (half of 1d4: 3 is 1), b fails (1d4: 2).
	a, b := Target{ID: "a", ArmorClass: 10, Save: 4, SaveKnown: true}, Target{ID: "b", ArmorClass: 10}
	e := &rulesv1.TrapEffect{
		Attack: &rulesv1.TrapAttack{Bonus: 0, Count: 3, Damage: trapDmg("1d6", modesPierce)},
		Save:   dexSave(everyoneSaves, rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_HALF),
	}
	// Order of the faces: dart 1 (14), its damage (4), dart 2 (2: miss on b), dart 3 (11: hit on a), its
	// damage (2), then the saves: a 18 (+4 passes), its half damage 3, b 3 (fails), its damage 2.
	s := &scripted{faces: []int{14, 4, 2, 11, 2, 18, 3, 3, 2}}
	out, err := Resolve(e, []Target{a, b}, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if len(s.faces) != 0 {
		t.Fatalf("faces left = %v, want none", s.faces)
	}
	wantA := Outcome{
		Target: a,
		Attacks: []AttackRoll{
			{D20: 14, Total: 14, ArmorClass: 10, Hit: true},
			{D20: 11, Total: 11, ArmorClass: 10, Hit: true},
		},
		Saves: []SaveRoll{{D20: 18, Bonus: 4, Total: 22, DC: 12, Known: true, Saved: true}},
		Damages: []DamageRoll{
			{Count: 1, Sides: 6, Faces: []int{4}, DamageType: modesPierce, RollTotal: 4, Amount: 4},
			{Count: 1, Sides: 6, Faces: []int{2}, DamageType: modesPierce, RollTotal: 2, Amount: 2},
			{Count: 1, Sides: 4, Faces: []int{3}, DamageType: modesPoison, RollTotal: 3, Amount: 1, Half: true},
		},
	}
	wantB := Outcome{
		Target:     b,
		Attacks:    []AttackRoll{{D20: 2, Total: 2, ArmorClass: 10}},
		Saves:      []SaveRoll{{D20: 3, Total: 3, DC: 12}},
		Damages:    []DamageRoll{{Count: 1, Sides: 4, Faces: []int{2}, DamageType: modesPoison, RollTotal: 2, Amount: 2}},
		Conditions: []string{"condition:poisoned"},
	}
	if !reflect.DeepEqual(out[0], wantA) || !reflect.DeepEqual(out[1], wantB) {
		t.Errorf("Resolve() =\n a %+v\n b %+v\nwant\n a %+v\n b %+v", out[0], out[1], wantA, wantB)
	}
}

func nobodyCaught(t *testing.T) {
	t.Parallel()
	s := &scripted{}
	out, err := Resolve(&rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{trapDmg("2d6", modesPierce)}}, nil, combat.CriticalDoubledDice, s.d20, s.dice, nil)
	if err != nil || len(out) != 0 {
		t.Errorf("Resolve() = %+v, %v; want nothing", out, err)
	}
}

func TestTrapResolveFailures(t *testing.T) {
	t.Parallel()
	const pierce = "damage-type:piercing"
	attack := &rulesv1.TrapAttack{Bonus: 20, Count: 1, Damage: trapDmg("1d6", pierce)}
	saveWith := func(pass rulesv1.TrapPassOutcome) *rulesv1.TrapSaveEffect {
		return &rulesv1.TrapSaveEffect{
			Ability: rulesv1.Ability_ABILITY_DEXTERITY, Dc: 30, AppliesTo: rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_CAUGHT, OnPass: pass,
			OnFail: &rulesv1.TrapOnFail{Damage: []*rulesv1.TrapDamage{trapDmg("1d4", pierce)}},
		}
	}
	target := Target{ID: "a", ArmorClass: 10, SaveKnown: true, SaveDice: []rollmarks.Die{{Key: "effect:bless", Faces: 4, Sign: 1}}}
	for _, tc := range []struct {
		name    string
		effect  *rulesv1.TrapEffect
		failAt  int // the call of the roller that fails (a d20 or a damage roll)
		extra   bool
		wantErr string
	}{
		{"the d20 of an attack", &rulesv1.TrapEffect{Attack: attack}, 1, false, "the dice broke"},
		{"the damage dice of a hit", &rulesv1.TrapEffect{Attack: attack}, 2, false, "the dice broke"},
		{"damage that always lands", &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{trapDmg("1d6", pierce)}}, 1, false, "the dice broke"},
		{"the d20 of a save", &rulesv1.TrapEffect{Save: saveWith(rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, 1, false, "the dice broke"},
		{"the dice an effect adds to a save", &rulesv1.TrapEffect{Save: saveWith(rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, 0, true, "the extra dice broke"},
		{"the damage of a failed save", &rulesv1.TrapEffect{Save: saveWith(rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, 2, false, "the dice broke"},
		{"a damage that does not read", &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{trapDmg("lots", pierce)}}, 0, false, `read the trap's damage "lots": `},
		{"a flat damage over 1000", &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{trapDmg("1001", pierce)}}, 0, false, `read the trap's damage "1001": a flat trap damage is 0 to 1000`},
		{"a negative flat damage", &rulesv1.TrapEffect{Damage: []*rulesv1.TrapDamage{trapDmg("-1", pierce)}}, 0, false, `read the trap's damage "-1": a flat trap damage is 0 to 1000`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := &failing{scripted: scripted{faces: []int{10, 1, 1, 1, 1}}, n: tc.failAt}
			var extra func([]rollmarks.Die) ([]rollmarks.Die, int, error)
			if tc.extra {
				extra = func([]rollmarks.Die) ([]rollmarks.Die, int, error) { return nil, 0, errors.New("the extra dice broke") }
			}
			out, err := Resolve(tc.effect, []Target{target}, combat.CriticalDoubledDice, f.d20, f.dice, extra)
			if err == nil || !strings.HasPrefix(err.Error(), tc.wantErr) || out != nil {
				t.Errorf("Resolve() = %+v, %v; want no outcomes and the error %q", out, err, tc.wantErr)
			}
		})
	}

	t.Run("the damage of a pass that halves it fails like any other", func(t *testing.T) {
		t.Parallel()
		// The save passes (d20 30 against DC 30), and the half damage's roll is the first damage roll.
		f := &failing{scripted: scripted{faces: []int{30}}}
		calls := 0
		rollDice := func(dice.Expr) (dice.Result, error) {
			calls++
			return dice.Result{}, errTrapDice
		}
		_, err := Resolve(&rulesv1.TrapEffect{Save: saveWith(rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_HALF)}, []Target{{ID: "a", SaveKnown: true}}, combat.CriticalDoubledDice, f.d20, rollDice, nil)
		if !errors.Is(err, errTrapDice) || calls != 1 {
			t.Errorf("Resolve() error = %v after %d damage rolls; want the dice error at the first", err, calls)
		}
	})

	t.Run("a lucky creature's second die can fail", func(t *testing.T) {
		t.Parallel()
		f := &failing{scripted: scripted{faces: []int{1}}, n: 2}
		_, err := Resolve(&rulesv1.TrapEffect{Save: saveWith(rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_NONE)}, []Target{{ID: "a", Lucky: true}}, combat.CriticalDoubledDice, f.d20, f.dice, nil)
		if !errors.Is(err, errTrapDice) {
			t.Errorf("Resolve() error = %v, want the dice error", err)
		}
	})

	t.Run("an attack's first die of two can fail", func(t *testing.T) {
		t.Parallel()
		f := &failing{scripted: scripted{faces: []int{10}}, n: 2}
		_, err := Resolve(&rulesv1.TrapEffect{Attack: attack}, []Target{{ID: "a", AttackMode: combat.ModeAdvantage}}, combat.CriticalDoubledDice, f.d20, f.dice, nil)
		if !errors.Is(err, errTrapDice) {
			t.Errorf("Resolve() error = %v, want the dice error", err)
		}
	})
}
