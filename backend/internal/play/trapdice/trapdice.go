// Package trapdice is what a fired trap does to the creatures it caught (MR-035): the
// server rolls the trap's attack, its damage and each creature's saving throw, as
// it does for the saves of a spell, and this package is the arithmetic of it: no
// database, no combatant, only dice and numbers. Where the results go (a
// combatant's hit points, a pending damage, the vitals) is play's.
//
// The rules the table can read in docs/architecture/play/traps.md, row "The effect":
//   - The trap's attacks go round the caught creatures in order (attack 1 at the
//     first, 2 at the second, wrapping), each against the creature's armor class
//     with the trap's bonus; a hit rolls the attack's damage, doubled dice on a
//     natural 20, and a natural 1 misses.
//   - Damage that "always lands" is rolled for every creature caught.
//   - The saving throw is asked of every creature caught, or, for a trap that asks it
//     of the creatures it hit, once for each hit (each dart), with the creature's own bonus; on a failure its damage parts and its
//     condition apply, on a pass half the damage (rounded down) or none.
//   - Conditions of the effect go to every creature caught.
//   - Each damage part of each creature is its own roll.
package trapdice

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/rollmarks"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The d20 and the pair of them a roll with advantage or disadvantage takes.
const pairDice = 2

// Target is a creature the trap caught, with what the arithmetic needs of it.
type Target struct {
	// ID is the combatant (in a combat) or the character (outside one).
	ID string
	// ArmorClass is its AC for the trap's attacks (0 when the effect has none).
	ArmorClass int
	// Save is its saving throw bonus against the trap's ability, and SaveKnown says
	// its sheet has one (a basic-sheet NPC does not: d20 + 0).
	Save      int
	SaveKnown bool
	// AttackMode and SaveMode are the modes the trap's attack at this creature and its
	// saving throw roll with (SRD 5.1): the creature's conditions and states, and its
	// Danger Sense against a trap it knew. SaveAuto says it fails the save without
	// rolling (stunned, paralyzed, unconscious or petrified: Strength and Dexterity).
	// AttackSources and SaveSources are the circumstances, kept for the master's and the creature's player's line.
	AttackMode, SaveMode       combat.RollMode
	AttackSources, SaveSources []combat.Source
	Hide                       func(combat.Source) bool // Hide says which sources' origin is the master's
	SaveAuto                   bool
	// SaveDice are the dice the target's effects add to its saving throw (Bênção, Perdição).
	SaveDice []rollmarks.Die
	// Lucky says the target is a halfling player's character: the app rolls a 1 on its saving
	// throw again by itself (rollmarks.AutoLucky). The trap's attack roll is the trap's.
	Lucky bool
	// SaveFloor is the lowest number the d20 of its saving throw counts as: the table's minimum of the target's sheet.
	SaveFloor rollmarks.Floor
	// Facts are the creature's conditions and Evasion, which decide the share of the damage a
	// saving throw that halves it leaves (combat.HalfSaveShare).
	Facts combat.Creature
}

// DamageRoll is one damage part rolled for one creature.
type DamageRoll struct {
	Count, Sides, Bonus int // the dice rolled (count is doubled for a critical hit); 0 dice is a flat number
	Faces               []int
	DamageType          string
	RollTotal           int // the roll
	Amount              int // what lands: the roll, or half of it for a creature that saved
	Half                bool
	Critical            bool
	// CriticalMax is what the table's critical rule adds without rolling (the dice's
	// maximum, "máximo mais uma rolagem"), already in RollTotal; MaxRule says the
	// table had that rule when it fired.
	CriticalMax int
	MaxRule     bool
}

// AttackRoll is one attack of the trap at a creature.
type AttackRoll struct {
	D20, Bonus, Total int
	ArmorClass        int
	Hit, Critical     bool
	// Other is the d20 that did not count when the roll had advantage or disadvantage
	// (0 for a normal roll), Counted which of the two came first, and Mode the mode.
	Other, Counted int
	Mode           combat.RollMode
}

// SaveRoll is a creature's saving throw against the trap.
type SaveRoll struct {
	D20, Bonus, Total, DC int
	Saved, Known          bool
	// Other, Counted and Mode: see AttackRoll. Auto says the creature failed
	// without rolling.
	Other, Counted int
	Mode           combat.RollMode
	Auto           bool
	// Extra are the dice the target's effects added to the roll, already in Total and Bonus.
	Extra []rollmarks.Die
	// Lucky is the d20 the app rolled again for a lucky target after it showed a 1 (D20, Other
	// and Counted are the dice after it), nil when none was.
	Lucky *rollmarks.Reroll
	// CountedAs and CountedBy are the number the d20 counted as when a minimum raised it, and the feature
	// that did it; Total already uses it.
	CountedAs int32
	CountedBy string
}

// Outcome is what the trap did to one creature.
type Outcome struct {
	Target     Target
	Attacks    []AttackRoll
	Saves      []SaveRoll // one, or one for each hit (applies_to HIT)
	Damages    []DamageRoll
	Conditions []string // the keys the trap gives, each once
}

// trapAbilityKeys are the abilities as the sheets name them for a saving throw.
var trapAbilityKeys = map[rulesv1.Ability]string{
	rulesv1.Ability_ABILITY_STRENGTH: "str", rulesv1.Ability_ABILITY_DEXTERITY: "dex", rulesv1.Ability_ABILITY_CONSTITUTION: "con",
	rulesv1.Ability_ABILITY_INTELLIGENCE: "int", rulesv1.Ability_ABILITY_WISDOM: "wis", rulesv1.Ability_ABILITY_CHARISMA: "cha",
}

// SaveAbility is the ability key of the trap's saving throw, "" when it has none.
func SaveAbility(e *rulesv1.TrapEffect) string {
	if e.GetSave() == nil {
		return ""
	}
	return trapAbilityKeys[e.GetSave().GetAbility()]
}

// NeedsAC says the effect makes attack rolls.
func NeedsAC(e *rulesv1.TrapEffect) bool { return e.GetAttack() != nil }

// parseDice reads a trap's damage, "2d6" or a flat "1": the dice, and the
// flat number as a bonus on no dice.
func parseDice(s string) (dice.Expr, error) {
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 || n > 1000 {
			return dice.Expr{}, errors.New("a flat trap damage is 0 to 1000")
		}
		return dice.Expr{Modifier: n}, nil
	}
	return dice.Parse(s)
}

// Resolve rolls the trap's effect against the creatures it caught, in the
// order given. rule is the table's critical rule (RN-24), which a trap's critical
// hit follows like any other. d20 rolls one d20 and says its face; rollDice rolls
// damage dice.
func Resolve(
	e *rulesv1.TrapEffect, targets []Target, rule combat.CriticalRule, d20 func() (int, error), rollDice func(dice.Expr) (dice.Result, error), rollExtra func([]rollmarks.Die) ([]rollmarks.Die, int, error),
) ([]Outcome, error) {
	out := make([]Outcome, len(targets))
	for i, t := range targets {
		out[i].Target = t
	}
	if len(targets) == 0 {
		return out, nil
	}
	rolls := trapRolls{rule: rule, d20: d20, rollDice: rollDice, rollExtra: rollExtra}
	hits, err := rolls.attacks(e.GetAttack(), out)
	if err != nil {
		return nil, err
	}
	if err := rolls.landing(e, out); err != nil {
		return nil, err
	}
	if err := rolls.saves(e.GetSave(), out, hits); err != nil {
		return nil, err
	}
	return out, nil
}

// trapRolls are the dice of one resolution: the table's critical rule and the rolls the
// caller gives.
type trapRolls struct {
	rule      combat.CriticalRule
	d20       func() (int, error)
	rollDice  func(dice.Expr) (dice.Result, error)
	rollExtra func([]rollmarks.Die) ([]rollmarks.Die, int, error)
}

// attacks rolls the trap's attacks round the creatures (attack 1 at the first, 2 at the second,
// wrapping) and says how many of them hit each creature.
func (r trapRolls) attacks(a *rulesv1.TrapAttack, out []Outcome) ([]int, error) {
	hits := make([]int, len(out))
	if a == nil {
		return hits, nil
	}
	for n := range int(a.GetCount()) {
		i := n % len(out)
		hit, err := r.attack(a, &out[i])
		if err != nil {
			return nil, err
		}
		if hit {
			hits[i]++
		}
	}
	return hits, nil
}

// attack rolls one attack of the trap at a creature, and its damage when it hits.
func (r trapRolls) attack(a *rulesv1.TrapAttack, o *Outcome) (bool, error) {
	t := o.Target
	face, other, counted, err := rollModed(r.d20, t.AttackMode)
	if err != nil {
		return false, err
	}
	res := combat.ResolveAttack(int(a.GetBonus()), t.ArmorClass, face)
	o.Attacks = append(o.Attacks, AttackRoll{
		D20: face, Bonus: int(a.GetBonus()), Total: res.Total, ArmorClass: t.ArmorClass, Hit: res.Hit, Critical: res.Critical,
		Other: other, Counted: counted, Mode: t.AttackMode,
	})
	if !res.Hit {
		return false, nil
	}
	dmg, err := r.damage(a.GetDamage(), res.Critical, false)
	if err != nil {
		return false, err
	}
	o.Damages = append(o.Damages, dmg)
	return true, nil
}

// landing rolls the damage that always lands and gives the conditions of the effect, to every
// creature caught.
func (r trapRolls) landing(e *rulesv1.TrapEffect, out []Outcome) error {
	for i := range out {
		if err := r.addDamages(&out[i], e.GetDamage(), false); err != nil {
			return err
		}
		for _, c := range e.GetConditions() {
			out[i].Conditions = appendOnce(out[i].Conditions, c.GetConditionKey())
		}
	}
	return nil
}

// saves asks the saving throw: once of each creature caught, or, when the trap asks it of the
// creatures it hit, once for each hit (each dart is its own).
func (r trapRolls) saves(sv *rulesv1.TrapSaveEffect, out []Outcome, hits []int) error {
	if sv == nil {
		return nil
	}
	for i := range out {
		asks := 1
		if sv.GetAppliesTo() == rulesv1.TrapSaveApplies_TRAP_SAVE_APPLIES_HIT {
			asks = hits[i]
		}
		for range asks {
			roll, err := r.save(sv, out[i].Target)
			if err != nil {
				return err
			}
			out[i].Saves = append(out[i].Saves, roll)
			if err := r.saveOutcome(sv, &out[i], roll.Saved); err != nil {
				return err
			}
		}
	}
	return nil
}

// save rolls one saving throw of a creature against the trap: no die for a creature that fails
// it without rolling.
func (r trapRolls) save(sv *rulesv1.TrapSaveEffect, t Target) (SaveRoll, error) {
	dc := int(sv.GetDc())
	if t.SaveAuto {
		return SaveRoll{Bonus: t.Save, DC: dc, Known: t.SaveKnown, Auto: true}, nil
	}
	face, other, counted, lucky, err := rollModedLucky(r.d20, t.SaveMode, t.Lucky)
	if err != nil {
		return SaveRoll{}, err
	}
	extra, delta, err := r.saveDice(t)
	if err != nil {
		return SaveRoll{}, err
	}
	value := rollmarks.CountedFace(face, t.SaveFloor)
	roll := SaveRoll{D20: face, Bonus: t.Save + delta, Total: value + t.Save + delta, DC: dc, Known: t.SaveKnown, Other: other, Counted: counted, Mode: t.SaveMode, Extra: extra, Lucky: lucky}
	if value != face {
		roll.CountedAs, roll.CountedBy = rollmarks.CountedAs(face, value), t.SaveFloor.Source
	}
	roll.Saved = combat.SaveSucceeded(roll.Total, roll.DC)
	return roll, nil
}

// saveDice rolls the dice the creature's effects add to its saving throw, when the caller gives
// a roller for them.
func (r trapRolls) saveDice(t Target) ([]rollmarks.Die, int, error) {
	if r.rollExtra == nil || len(t.SaveDice) == 0 {
		return nil, 0, nil
	}
	return r.rollExtra(t.SaveDice)
}

// saveOutcome is what a saving throw does: a failure gives the damage and the condition of
// the failure, a pass of "half" gives that damage halved.
func (r trapRolls) saveOutcome(sv *rulesv1.TrapSaveEffect, o *Outcome, saved bool) error {
	share := combat.ShareFull
	switch {
	case sv.GetOnPass() == rulesv1.TrapPassOutcome_TRAP_PASS_OUTCOME_HALF:
		// Evasion: a Dexterity save that passes takes none, one that fails takes half.
		share = combat.HalfSaveShare(o.Target.Facts, trapAbilityKeys[sv.GetAbility()], saved)
	case saved:
		share = combat.ShareNone
	}
	if !saved {
		if c := sv.GetOnFail().GetCondition(); c != nil {
			o.Conditions = appendOnce(o.Conditions, c.GetConditionKey())
		}
	}
	if share == combat.ShareNone {
		return nil
	}
	return r.addDamages(o, sv.GetOnFail().GetDamage(), share == combat.ShareHalf)
}

// addDamages rolls each damage part for a creature, every part its own roll.
func (r trapRolls) addDamages(o *Outcome, parts []*rulesv1.TrapDamage, half bool) error {
	for _, d := range parts {
		dmg, err := r.damage(d, false, half)
		if err != nil {
			return err
		}
		o.Damages = append(o.Damages, dmg)
	}
	return nil
}

// damage rolls one damage part: the dice (doubled on a critical hit by the table's rule), or the
// flat number, and half of it for a creature that saved.
func (r trapRolls) damage(d *rulesv1.TrapDamage, critical, half bool) (DamageRoll, error) {
	expr, err := parseDice(d.GetDice())
	if err != nil {
		return DamageRoll{}, fmt.Errorf("read the trap's damage %q: %w", d.GetDice(), err)
	}
	roll := DamageRoll{DamageType: d.GetDamageTypeKey(), Critical: critical, Half: half, Bonus: expr.Modifier, MaxRule: critical && r.rule == combat.CriticalMaxPlusRoll}
	if err := r.rollParts(&roll, expr, critical); err != nil {
		return DamageRoll{}, err
	}
	roll.Amount = roll.RollTotal
	if half {
		roll.Amount = combat.HalfDamage(roll.RollTotal)
	}
	return roll, nil
}

// rollParts rolls the dice of a damage into its roll; a flat number has no dice.
func (r trapRolls) rollParts(roll *DamageRoll, expr dice.Expr, critical bool) error {
	if expr.Count == 0 {
		roll.RollTotal = expr.Modifier
		return nil
	}
	count, fixed := combat.CriticalDice(rules.DiceFormula{Count: expr.Count, Sides: expr.Sides}, critical, r.rule)
	expr.Count = count
	res, err := r.rollDice(expr)
	if err != nil {
		return err
	}
	roll.Count, roll.Sides, roll.Faces, roll.CriticalMax, roll.RollTotal = expr.Count, expr.Sides, res.Faces, fixed, res.Total+fixed
	return nil
}

func appendOnce(list []string, key string) []string {
	if slices.Contains(list, key) {
		return list
	}
	return append(list, key)
}

// rollModed rolls the d20 of a roll with the mode: one die, or two with advantage or
// disadvantage. It returns the die that counts, the other one (0 when there was one) and
// which of the two was rolled first.
func rollModed(d20 func() (int, error), mode combat.RollMode) (face, other, counted int, err error) {
	face, other, counted, _, err = rollModedLucky(d20, mode, false)
	return face, other, counted, err
}

// rollModedLucky is rollModed for a creature's saving throw: for a lucky creature (a halfling
// player's character) the first die that shows a 1 is rolled again by itself before the die that
// counts is picked (rollmarks.AutoLucky), and reroll says what it did (nil when nothing).
func rollModedLucky(d20 func() (int, error), mode combat.RollMode, lucky bool) (face, other, counted int, reroll *rollmarks.Reroll, err error) {
	faces := make([]int, mode.Dice())
	for i := range faces {
		if faces[i], err = d20(); err != nil {
			return 0, 0, 0, nil, err
		}
	}
	if faces, reroll, err = rollmarks.AutoLucky(faces, lucky, d20); err != nil {
		return 0, 0, 0, nil, err
	}
	counted = mode.Pick(faces)
	face = faces[counted]
	if len(faces) == pairDice {
		other = faces[1-counted]
	}
	return face, other, counted, reroll, nil
}
