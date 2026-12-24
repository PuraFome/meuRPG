package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The plain undo of a roll with a second creature puts both creatures back as they were before it (#868).

// cantripOnTwo is Toren's cantrip on the goblin with Vulto as the second creature, both damages rolled in the app. before
// runs on the fight before the attack.
func cantripOnTwo(t *testing.T, before func(a *armed, e *playv1.Encounter)) (a *armed, e *playv1.Encounter) {
	t.Helper()
	a, e, vulto := vultoFight(t, secondWizard())
	before(a, e)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	a.h.roller.queue(3, 4, 5)
	a.mustDamage(t, a.caio, e, hit.GetPendingDamage().GetId(), second(vulto))
	return a, e
}

// dropToOne leaves the NPC with one hit point.
func (a *armed) dropToOne(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	hp, _, _ := a.hp(t, label)
	if _, err := a.adjustHP(t, e, label, damageHP(hp-1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints(%s) error = %v", label, err)
	}
}

// concentrationHeld is the spell the NPC concentrates on and whether the target still has its effect.
func (a *armed) concentrationHeld(t *testing.T, caster, target, key string) (spell string, held bool) {
	t.Helper()
	e := a.get(t, a.master)
	held = slices.ContainsFunc(byLabel(t, e, target).GetEffects(), func(f *playv1.LastingEffect) bool { return f.GetSourceKey() == key })
	return byLabel(t, e, caster).GetConcentrationSpell(), held
}

// bothConcentrate has the goblin and Vulto, each with one hit point, hold a Bless on a player's character.
func bothConcentrate(t *testing.T) func(a *armed, e *playv1.Encounter) {
	t.Helper()
	return func(a *armed, e *playv1.Encounter) {
		for caster, target := range map[string]string{"Goblin": "Brisa", "Vulto": "Pensantus"} {
			a.dropToOne(t, e, caster)
			a.mustAddEffect(t, e, "spell:bless", []string{target}, all(a.rounds(t, 5, caster), a.by(t, caster)))
		}
	}
}

// wantBoth checks the hit points, concentration and effect of the hit's target and of the second creature.
func (a *armed) wantBoth(t *testing.T, when string, goblinUp, vultoUp bool) {
	t.Helper()
	for _, c := range []struct {
		caster, target string
		up             bool
	}{{"Goblin", "Brisa", goblinUp}, {"Vulto", "Pensantus", vultoUp}} {
		hp, _, _ := a.hp(t, c.caster)
		spell, held := a.concentrationHeld(t, c.caster, c.target, "spell:bless")
		wantHP, wantSpell := int32(0), ""
		if c.up {
			wantHP, wantSpell = 1, "spell:bless"
		}
		if hp != wantHP || spell != wantSpell || held != c.up {
			t.Errorf("%s: %s %d hit points, concentration %q, effect held %v; want %d, %q, %v", when, c.caster, hp, spell, held, wantHP, wantSpell, c.up)
		}
	}
}

// One roll ends both concentrations: its undo gives both back.
func TestTheUndoOfARollGivesBackBothConcentrationsItEnded(t *testing.T) {
	t.Parallel()
	a, e := cantripOnTwo(t, bothConcentrate(t))
	a.wantBoth(t, "after the roll", false, false)
	a.undoLast(t, e)
	a.wantBoth(t, "after the undo of the roll", true, true)
}

// The goblin holds a Heroism on Vulto. The hit drops the goblin, which ends it and takes Vulto's temporary hit points,
// and then the second damage lands on Vulto: the undo of the roll gives Vulto the temporary hit points back.
func TestTheUndoOfARollGivesBackTheTemporaryHitPointsTheHitTookFromTheSecondCreature(t *testing.T) {
	t.Parallel()
	const temp = int32(2)
	var hpBefore, tempBefore int32
	a, e := cantripOnTwo(t, func(a *armed, e *playv1.Encounter) {
		a.dropToOne(t, e, "Goblin")
		a.mustAddEffect(t, e, heroismKey, []string{"Vulto"}, all(a.rounds(t, 5, "Goblin"), a.by(t, "Goblin")))
		a.execSQL(t, `UPDATE combatants SET hp_temp = $2 WHERE id = $1`, a.id(t, "Vulto"), temp)
		hpBefore, tempBefore, _ = a.hp(t, "Vulto")
	})
	if _, got, _ := a.hp(t, "Vulto"); got != 0 {
		t.Fatalf("after the roll Vulto has %d temporary hit points, want the Heroism's gone", got)
	}
	a.undoLast(t, e)
	hp, got, _ := a.hp(t, "Vulto")
	if goblin, _, _ := a.hp(t, "Goblin"); hp != hpBefore || got != tempBefore || goblin != 1 {
		t.Errorf("after the undo: Vulto %d hit points and %d temporary, Goblin %d; want %d and %d, 1", hp, got, goblin, hpBefore, tempBefore)
	}
}

// Vulto holds a Heroism on the goblin. The hit takes from the goblin's temporary hit points and the second damage drops
// Vulto, which ends it and takes the rest: the undo of the roll gives the goblin all of them back.
func TestTheUndoOfARollGivesBackTheTemporaryHitPointsTheSecondDamageTookFromTheHitsTarget(t *testing.T) {
	t.Parallel()
	const temp = int32(30)
	var full int32
	a, e := cantripOnTwo(t, func(a *armed, e *playv1.Encounter) {
		a.dropToOne(t, e, "Vulto")
		a.mustAddEffect(t, e, heroismKey, []string{"Goblin"}, all(a.rounds(t, 5, "Vulto"), a.by(t, "Vulto")))
		a.execSQL(t, `UPDATE combatants SET hp_temp = $2 WHERE id = $1`, a.id(t, "Goblin"), temp)
		full, _, _ = a.hp(t, "Goblin")
	})
	step := func(when string, wantTemp int32, up bool) {
		t.Helper()
		hp, got, _ := a.hp(t, "Goblin")
		other, _, _ := a.hp(t, "Vulto")
		spell, held := a.concentrationHeld(t, "Vulto", "Goblin", heroismKey)
		wantOther, wantSpell := int32(0), ""
		if up {
			wantOther, wantSpell = 1, heroismKey
		}
		if hp != full || got != wantTemp || other != wantOther || spell != wantSpell || held != up {
			t.Errorf("%s: Goblin %d hit points and %d temporary, Vulto %d, concentration %q, effect held %v; want %d and %d, %d, %q, %v",
				when, hp, got, other, spell, held, full, wantTemp, wantOther, wantSpell, up)
		}
	}
	step("after the roll", 0, false)
	a.undoLast(t, e)
	step("after the undo", temp, true)
}
