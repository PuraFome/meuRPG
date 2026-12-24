package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The master's steps on a damage that has no attacker (a mark's on a creature the caster's player does not see), and
// how a spell's damage is taken by the resistances to nonmagical attacks. These tests need the database.

// damageLinesOf are the lines of effect damage u reads in the log.
func (a *armed) damageLinesOf(t *testing.T, u *user, e *playv1.Encounter) int {
	t.Helper()
	n := 0
	for _, l := range a.logEntries(t, u, e) {
		if l.GetEffect().GetChange() == playv1.CombatLogEffectChange_COMBAT_LOG_EFFECT_CHANGE_DAMAGE {
			n++
		}
	}
	return n
}

func TestTheMasterRollsTheUnseenDamageAndTheUndoPutsItBack(t *testing.T) {
	t.Parallel()
	for name, roll := range map[string]func(*playv1.RollDamageRequest){"typed": typedDamage(5), "in the app": inAppDamage} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := markFight(t, true)
			a.moveTo(t, e, "Goblin", 5, 3)
			got := a.wantWaiting(t, a.master, e, "Toren", "after the move", 1)
			before, _, _ := a.hp(t, "Goblin")
			a.mustDamage(t, a.master, e, got[0].GetId(), roll)
			if now, _, _ := a.hp(t, "Goblin"); now >= before {
				t.Errorf("the goblin's hit points = %d, want less than %d", now, before)
			}
			// The goblin is an NPC: it takes the damage when rolled, so there is nothing for "Aplicar" to apply.
			if _, err := a.settle(t, a.master, e, got[0].GetId(), true); err == nil {
				t.Error("ApplyPendingDamage() of a rolled damage of an NPC: want a refusal")
			}
			if n := a.damageLinesOf(t, a.caio, e); n != 0 {
				t.Errorf("the caster's player reads %d damage lines, want none", n)
			}
			a.mustUndo(t, e)
			if now, _, _ := a.hp(t, "Goblin"); now != before {
				t.Errorf("the goblin's hit points after the undo = %d, want %d", now, before)
			}
			a.wantWaiting(t, a.master, e, "Toren", "after the undo of the roll", 1)
			a.wantWaiting(t, a.caio, e, "Toren", "after the undo of the roll", 0)
		})
	}
}

func TestTheMasterDiscardsTheUnseenDamageAndTheUndoPutsItBack(t *testing.T) {
	t.Parallel()
	a, e := markFight(t, true)
	a.moveTo(t, e, "Goblin", 5, 3)
	got := a.wantWaiting(t, a.master, e, "Toren", "after the move", 1)
	if _, err := a.settle(t, a.master, e, got[0].GetId(), false); err != nil {
		t.Fatalf("DiscardPendingDamage() error = %v", err)
	}
	a.wantWaiting(t, a.master, e, "Toren", "after the discard", 0)
	if n := a.damageLinesOf(t, a.caio, e); n != 0 {
		t.Errorf("the caster's player reads %d damage lines, want none", n)
	}
	a.mustUndo(t, e)
	a.wantWaiting(t, a.master, e, "Toren", "after the undo of the discard", 1)
	a.wantWaiting(t, a.caio, e, "Toren", "after the undo of the discard", 0)
}

// The mark's damage is a spell's: a wraith, resistant to nonmagical slashing, takes all of a slashing mark.
func TestAMarksDamageIsNotHalvedByTheResistanceToNonmagicalAttacks(t *testing.T) {
	t.Parallel()
	party := newArmedWith(t, func(a *armed) {
		a.createEmber(t, &rulesv1.TableSpellWeaponAttack{
			OnMove: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:slashing", PerTier: "1d8"},
		})
		a.toren = a.emberHero(t, a.caio, "Toren", 5)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 1,
			&rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 16, Wisdom: 10, Charisma: 8}, nil, []string{fireBolt})
		a.bri = a.emberHero(t, a.bia, "Brisa", 5)
	})
	a, e, wraith := creatureFightOf(t, party, false, "monster:wraith", false)
	e = a.passTo(t, e, "Toren")
	a.put(t, "Toren", 9, 5)
	a.markHit(t, a.caio, e, "Toren", wraith)
	e = a.passTo(t, e, wraith)
	before, _, _ := a.hp(t, wraith)
	a.moveTo(t, e, wraith, 11, 5)
	got := a.wantWaiting(t, a.caio, e, "Toren", "after the move", 1)
	a.mustDamage(t, a.caio, e, got[0].GetId(), typedDamage(6))
	if now, _, _ := a.hp(t, wraith); now != before-6 {
		t.Errorf("the wraith's hit points = %d, want %d: the whole damage", now, before-6)
	}
}
