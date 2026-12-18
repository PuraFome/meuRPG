package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// #1210: a spell attack may take its own caster as the target. SRD 5.1, Spellcasting, "Targeting Yourself": a spell
// whose target is "a creature" may be aimed at the caster unless it names a hostile creature or one other than the caster.
// Fire Bolt and Guiding Bolt say only "a creature", so the caster is a target they can take, and the attack is rolled
// against the caster's own armor class. A weapon attack on oneself is a different matter and stays refused. These tests
// need the database (MEURPG_TEST_DATABASE_URL).

// ownTargetTable is a sorcerer (Pensantus, Fire Bolt), a cleric (Brisa, Guiding Bolt) and a fighter (Toren, a battleaxe)
// in the usual start of threeAndAGoblin: Toren, Pensantus, the goblin, then Brisa.
func ownTargetTable(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 2,
			&rulesv1.AbilityScores{Strength: 16, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 10, Charisma: 8}, []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:sorcerer", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 10, Charisma: 16}, nil,
			[]string{fireBolt}, []string{magicMissileSpell, shieldSpell}, nil)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 14, Intelligence: 10, Wisdom: 16, Charisma: 8}, []string{maceKey},
			nil, nil, []string{guidingBolt})
	})
	return a, a.threeAndAGoblin(t)
}

// armorClassOf is the armor class the master reads on a combatant.
func (a *armed) armorClassOf(t *testing.T, label string) int32 {
	t.Helper()
	return byLabel(t, a.get(t, a.master), label).GetArmorClass()
}

// A sorcerer rolls Fire Bolt at its own character: the roll is made against its own armor class (on main:
// invalid_argument, "an attacker cannot be its own target").
func TestIssue1210_FireBoltAtItsOwnCaster(t *testing.T) {
	t.Parallel()
	a, _ := ownTargetTable(t)
	e := a.turnOf(t, "Pensantus")
	res, err := a.attack(t, a.ana, e, "Pensantus", fireBolt, "Pensantus", d20(15))
	if err != nil {
		t.Fatalf("Fire Bolt at its own caster error = %v, want the attack rolled", err)
	}
	if got, want := res.GetRoll().GetTargetArmorClass(), a.armorClassOf(t, "Pensantus"); got != want {
		t.Errorf("the roll is against armor class %d, want the caster's own %d", got, want)
	}
	if res.GetRoll().GetD20() == nil {
		t.Errorf("no d20 in the roll: %v", res.GetRoll())
	}
}

// A cleric casts Guiding Bolt at itself: the attack is rolled against its own armor class (on main: invalid_argument,
// "a spell attack is not aimed at its caster").
func TestIssue1210_GuidingBoltAtItsOwnCaster(t *testing.T) {
	t.Parallel()
	a, _ := ownTargetTable(t)
	e := a.turnOf(t, "Brisa")
	res, err := a.cast(t, a.bia, e, "Brisa", guidingBolt, slotOfLevel(1), a.at(t, "Brisa"), d20Face(15))
	if err != nil {
		t.Fatalf("Guiding Bolt at its own caster error = %v, want the attack rolled", err)
	}
	got := a.targetOf(t, e, res, "Brisa")
	if got.GetAttackRoll() == nil || got.GetOutcome() == playv1.AttackOutcome_ATTACK_OUTCOME_UNSPECIFIED {
		t.Errorf("the cast's result for the caster = %v, want an attack roll and an outcome", got)
	}
	if used := usedSlots(a.vitals(t, a.bri), 1); used != 1 {
		t.Errorf("1st-level slots used = %d, want 1", used)
	}
}

// The turn options list the caster among the targets of its Fire Bolt row, and the other creatures stay listed.
func TestIssue1210_TheCasterIsListedAsATargetOfItsFireBolt(t *testing.T) {
	t.Parallel()
	a, _ := ownTargetTable(t)
	e := a.turnOf(t, "Pensantus")
	opts := a.mustOptions(t, a.ana, e, "Pensantus")
	if targetOf(opts, fireBolt, "Goblin") == nil {
		t.Fatalf("Fire Bolt lists no goblin: %v", opts.GetAttackTargets())
	}
	if tg := targetOf(opts, fireBolt, "Pensantus"); tg == nil || tg.GetUntargetable() {
		t.Errorf("Fire Bolt's target for the caster = %v, want a listed, targetable row", tg)
	}
}

// Contrast: a weapon attack at its own wielder stays refused (the SRD says nothing of striking oneself).
func TestIssue1210_AWeaponAttackAtItsWielderStaysRefused(t *testing.T) {
	t.Parallel()
	a, e := ownTargetTable(t)
	_, err := a.attack(t, a.caio, e, "Toren", battleaxe, "Toren", d20(15))
	wantCode(t, "a battleaxe attack at its wielder", err, connect.CodeInvalidArgument)
}

// Contrast: a cast of an attack spell with no target is not aimed at its caster by itself: it is refused, or it
// names nobody, but the caster is never the target of the attack unless named.
func TestIssue1210_AnAttackSpellWithNoTargetIsNotAimedAtItsCaster(t *testing.T) {
	t.Parallel()
	a, _ := ownTargetTable(t)
	e := a.turnOf(t, "Brisa")
	res, err := a.cast(t, a.bia, e, "Brisa", guidingBolt, slotOfLevel(1), nil, noCastRoll)
	if err != nil {
		return
	}
	for _, tg := range res.GetCast().GetTargets() {
		if tg.GetCombatantId() == a.id(t, "Brisa") {
			t.Errorf("a Guiding Bolt cast with no target hit its caster: %v", tg)
		}
	}
}
