package play

import (
	"slices"
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// What the second damage did to its creature is apart from what the hit did: the take-out takes back the hit's alone, the
// roll of the awaited sum carries the second's, and its undo takes both back.

// sneakOnGoblin is a rogue's cantrip on Pensantus with the goblin as the second creature. before runs on the fight before
// the attack. It gives the hit's pending damage, the second's and the function that rolls both.
func sneakOnGoblin(t *testing.T, before func(a *armed, e *playv1.Encounter)) (a *armed, e *playv1.Encounter, id, two string) {
	t.Helper()
	rogue := weaponHero{classes: []*charactersv1.ClassLevel{{ClassKey: "class:rogue", Level: 4}, {ClassKey: "class:wizard", Level: 1}}, weapons: []string{"equipment:dagger"}, second: true}
	a, e = weaponDuel(t, rogue, 1)
	a.moveTo(t, e, "Pensantus", 3, 4)
	a.moveTo(t, e, "Brisa", 3, 5)
	before(a, e)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberDagger, "Pensantus", d20(15))
	id = hit.GetPendingDamage().GetId()
	res := a.mustDamage(t, a.caio, e, id, func(r *playv1.RollDamageRequest) {
		extrasMarked([]*playv1.SelectedExtra{{Key: "sneak-attack"}},
			&playv1.TypedPart{DamageType: groupPiercing, Sum: 5}, &playv1.TypedPart{PartKey: emberKey, Sum: 1}, &playv1.TypedPart{PartKey: "second", Sum: 1})(r)
		r.SecondTargetId = a.id(t, "Goblin")
	})
	return a, e, id, res.GetCastPendingDamages()[0].GetId()
}

// The second damage drops a goblin that holds a Bless on Brisa by concentration: at every step its hit points, its
// concentration and the effect agree.
func TestTheConcentrationTheSecondDamageEndedFollowsItOverATakeOut(t *testing.T) {
	t.Parallel()
	const bless = "spell:bless"
	a, e, id, _ := sneakOnGoblin(t, func(a *armed, e *playv1.Encounter) {
		hp, _, _ := a.hp(t, "Goblin")
		if _, err := a.adjustHP(t, e, "Goblin", damageHP(hp-1)); err != nil {
			t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
		}
		a.mustAddEffect(t, e, bless, []string{"Brisa"}, all(a.rounds(t, 5, "Goblin"), a.by(t, "Goblin")))
	})
	step := func(when string, up bool) {
		t.Helper()
		hp, _, _ := a.hp(t, "Goblin")
		conc := byLabel(t, a.get(t, a.master), "Goblin").GetConcentrationSpell()
		held := slices.ContainsFunc(byLabel(t, a.get(t, a.master), "Brisa").GetEffects(), func(f *playv1.LastingEffect) bool { return f.GetSourceKey() == bless })
		wantHP, wantConc := int32(0), ""
		if up {
			wantHP, wantConc = 1, bless
		}
		if hp != wantHP || conc != wantConc || held != up {
			t.Errorf("%s: Goblin %d hit points, concentration %q, effect held %v; want %d, %q, %v", when, hp, conc, held, wantHP, wantConc, up)
		}
	}
	step("after the roll", false)
	a.takeSneakOut(t, e, id)
	step("after the take-out", false)
	a.h.roller.queue(2)
	a.mustDamage(t, a.caio, e, id, inAppDamage)
	step("after the sum", false)
	a.undoLast(t, e)
	step("after the undo of the sum", true)
}

// A second creature damaged again before the take-out does not lock the undo of the sum: its damage stays where it is,
// and the undo takes back the hit's alone.
func TestASecondCreatureDamagedAgainDoesNotLockTheUndoOfTheSum(t *testing.T) {
	t.Parallel()
	a, e, id, two := sneakOnGoblin(t, func(*armed, *playv1.Encounter) {})
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(1)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	hurt, _, _ := a.hp(t, "Goblin")
	a.takeSneakOut(t, e, id)
	a.h.roller.queue(2)
	a.mustDamage(t, a.caio, e, id, inAppDamage)
	a.undoLast(t, e)
	var rows int
	if err := a.h.pool.QueryRow(t.Context(), `SELECT count(*) FROM pending_damages WHERE id = $1`, two).Scan(&rows); err != nil {
		t.Fatalf("count the second damage: %v", err)
	}
	if got, _, _ := a.hp(t, "Goblin"); got != hurt || rows != 1 || a.attackLineOf(t, a.master, e).GetSecondCreature() == nil {
		t.Errorf("after the undo of the sum: Goblin %d hit points (was %d), %d rows of the second damage; want both as they were", got, hurt, rows)
	}
}
