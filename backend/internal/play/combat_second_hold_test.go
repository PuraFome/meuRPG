package play

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The second damage reaches back to the hit's target, and both damages of one roll end a concentration (#868).

// sneakOnTwo is a rogue's cantrip on the goblin with Vulto as the second creature. before runs on the fight before the
// attack. It gives the hit's pending damage.
func sneakOnTwo(t *testing.T, before func(a *armed, e *playv1.Encounter)) (a *armed, e *playv1.Encounter, id string) {
	t.Helper()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e, vulto := vultoFight(t, rogue)
	before(a, e)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Goblin", d20(15))
	id = hit.GetPendingDamage().GetId()
	a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked([]*playv1.SelectedExtra{{Key: "sneak-attack"}},
			&playv1.TypedPart{DamageType: groupPiercing, Sum: 5}, &playv1.TypedPart{PartKey: emberKey, Sum: 1}, &playv1.TypedPart{PartKey: "second", Sum: 1})(r)
		r.SecondTargetId = vulto
	})
	return a, e, id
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

// Vulto holds a Heroism on the goblin, which has temporary hit points left after the hit. The second damage drops Vulto:
// the Heroism ends and takes them. The take-out, the sum and its undo keep both numbers of the goblin, and the damage
// lands once.
func TestTheTemporaryHitPointsTheSecondDamageTookFromTheHitsTargetFollowATakeOut(t *testing.T) {
	t.Parallel()
	const temp = int32(30)
	a, e, id := sneakOnTwo(t, func(a *armed, e *playv1.Encounter) {
		a.dropToOne(t, e, "Vulto")
		a.mustAddEffect(t, e, heroismKey, []string{"Goblin"}, all(a.rounds(t, 5, "Vulto"), a.by(t, "Vulto")))
		a.execSQL(t, `UPDATE combatants SET hp_temp = $2 WHERE id = $1`, a.id(t, "Goblin"), temp)
	})
	full, _, _ := a.hp(t, "Goblin")
	step := func(when string, wantHP, wantTemp int32, up bool) {
		t.Helper()
		hp, got, _ := a.hp(t, "Goblin")
		other, _, _ := a.hp(t, "Vulto")
		spell, held := a.concentrationHeld(t, "Vulto", "Goblin", heroismKey)
		wantOther, wantSpell := int32(0), ""
		if up {
			wantOther, wantSpell = 1, heroismKey
		}
		if hp != wantHP || got != wantTemp || other != wantOther || spell != wantSpell || held != up {
			t.Errorf("%s: Goblin %d hit points and %d temporary, Vulto %d, concentration %q, effect held %v; want %d and %d, %d, %q, %v",
				when, hp, got, other, spell, held, wantHP, wantTemp, wantOther, wantSpell, up)
		}
	}
	step("after the roll", full, 0, false)
	a.takeSneakOut(t, e, id)
	step("after the take-out", full, 0, false)
	a.h.roller.queue(1)
	res := a.mustDamage(t, a.caio, e, id, inAppDamage)
	step("after the sum", full-res.GetPendingDamage().GetAmount(), 0, false)
	a.undoLast(t, e)
	step("after the undo of the sum", full, temp, true)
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
	a, e, _ := sneakOnTwo(t, bothConcentrate(t))
	a.wantBoth(t, "after the roll", false, false)
	a.undoLast(t, e)
	a.wantBoth(t, "after the undo of the roll", true, true)
}

// The take-out gives back the hit's concentration alone, and the undo of the sum gives back both.
func TestBothConcentrationsARollEndedFollowTheirDamageOverATakeOut(t *testing.T) {
	t.Parallel()
	a, e, id := sneakOnTwo(t, bothConcentrate(t))
	a.takeSneakOut(t, e, id)
	a.wantBoth(t, "after the take-out", true, false)
	a.h.roller.queue(1)
	a.mustDamage(t, a.caio, e, id, inAppDamage)
	a.wantBoth(t, "after the sum", false, false)
	a.undoLast(t, e)
	a.wantBoth(t, "after the undo of the sum", true, true)
}
