package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The mark of a weapon cantrip (#868): the goblin it hits takes 1d8 of thunder the next time it moves on its own.
// The names are invented. These tests need the database (MEURPG_TEST_DATABASE_URL).

// markFight is a fight where Toren has hit the goblin with the cantrip and the goblin's turn runs, not moved yet.
func markFight(t *testing.T, hidden bool) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := cantripFightRolling(t, &rulesv1.TableSpellWeaponAttack{
		OnMove: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:thunder", PerTier: "1d8"},
	}, 40, 8) // Toren, Pensantus, Goblin (8), Brisa (4)
	wantMarkOrder(t, e)
	a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(15))
	a.wantEffects(t, e, "after the hit", "Goblin", emberKey, 1)
	pending := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()
	a.mustDamage(t, a.caio, e, pending[0].GetId(), inAppDamage)
	if hidden {
		a.setHidden(t, e, "Goblin")
	}
	e = a.passTo(t, e, "Goblin")
	return a, e
}

// waitingOf are the damages still to roll that u reads for the combatant of the label.
func (a *armed) waitingOf(t *testing.T, u *user, e *playv1.Encounter, label string) []*playv1.PendingDamage {
	t.Helper()
	return slices.DeleteFunc(a.mustOptions(t, u, e, label).GetPendingDamages(), func(p *playv1.PendingDamage) bool {
		return p.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_AWAITING_ROLL
	})
}

// wantMarkUnnamed checks that a player who is not the caster's reads no name of the mark's spell in the damage. No call
// answers one with it today (listsDamageOf), so the test asks the view itself.
func (a *armed) wantMarkUnnamed(t *testing.T, e *playv1.Encounter, id string) {
	t.Helper()
	p, err := a.h.svc.queries.GetPendingDamage(t.Context(), playdb.GetPendingDamageParams{EncounterID: e.GetId(), ID: id})
	if err != nil {
		t.Fatalf("GetPendingDamage() error = %v", err)
	}
	cs, err := a.h.svc.queries.ListCombatants(t.Context(), e.GetId())
	if err != nil {
		t.Fatalf("ListCombatants() error = %v", err)
	}
	if name := a.h.svc.pendingView(t.Context(), a.campaignID, p, cs, combatViewer{userID: "another player"}).GetMoveMarkNamePt(); name != "" {
		t.Errorf("another player reads the mark's name %q in the damage", name)
	}
}

func TestAMarkedCreatureThatWalksOpensTheDamageOnce(t *testing.T) {
	t.Parallel()
	a, e := markFight(t, false)
	a.moveTo(t, e, "Goblin", 5, 3)
	a.wantEffects(t, e, "after the move", "Goblin", emberKey, 0)
	got := a.waitingOf(t, a.caio, e, "Toren")
	if len(got) != 1 || got[0].GetDiceCount() != 1 || got[0].GetDiceSides() != 8 || got[0].GetAttackKey() != emberKey {
		t.Fatalf("the caster's waiting damages = %v, want one 1d8 of the spell", got)
	}
	// The damage a mark opens is named, so that a card can say the creature moved.
	if named := a.waitingOf(t, a.master, e, "Toren"); len(named) != 1 || named[0].GetMoveMarkNamePt() != "Lâmina de Brasa" {
		t.Errorf("the master's damages = %v, want one that names the spell of the mark", named)
	}
	a.wantMarkUnnamed(t, e, got[0].GetId())
	a.moveTo(t, e, "Goblin", 6, 3)
	if again := a.waitingOf(t, a.caio, e, "Toren"); len(again) != 1 {
		t.Errorf("after a second move: %v, want the one damage", again)
	}
	a.mustDamage(t, a.caio, e, got[0].GetId(), typedDamage(5))
}

func TestAPlacementOfAMarkedCreatureOutOfItsTurnFiresNothing(t *testing.T) {
	t.Parallel()
	a, e := markFight(t, false)
	e = a.passTo(t, e, "Brisa") // after the goblin's turn and before the caster's: the mark is still there
	a.moveTo(t, e, "Goblin", 5, 3)
	a.wantEffects(t, e, "after the placement", "Goblin", emberKey, 1)
	if got := a.waitingOf(t, a.master, e, "Toren"); len(got) != 0 {
		t.Errorf("waiting damages = %v, want none", got)
	}
}

func TestTheUndoOfTheMoveTakesTheDamageAndPutsTheMarkBack(t *testing.T) {
	t.Parallel()
	a, e := markFight(t, false)
	a.moveTo(t, e, "Goblin", 5, 3)
	a.mustUndo(t, e)
	a.wantEffects(t, e, "after the undo", "Goblin", emberKey, 1)
	if got := a.waitingOf(t, a.master, e, "Toren"); len(got) != 0 {
		t.Errorf("waiting damages after the undo = %v, want none", got)
	}
}

// The caster's player does not see the target: the damage is the master's alone, and the master rolls it.
func TestTheDamageOfAMarkOnAnUnseenCreatureIsTheMasters(t *testing.T) {
	t.Parallel()
	a, e := markFight(t, true)
	a.moveTo(t, e, "Goblin", 5, 3)
	if got := a.waitingOf(t, a.caio, e, "Toren"); len(got) != 0 {
		t.Errorf("the caster's player reads %v, want nothing", got)
	}
	got := a.waitingOf(t, a.master, e, "Toren")
	if len(got) != 1 || got[0].GetAttackerId() != "" || got[0].GetAttackKey() != emberKey {
		t.Fatalf("the master's waiting damages = %v, want one of the spell with no attacker", got)
	}
	if name := got[0].GetMoveMarkNamePt(); name != "Lâmina de Brasa" {
		t.Errorf("the quiet damage names the mark %q, want the spell", name)
	}
	a.mustDamage(t, a.master, e, got[0].GetId(), typedDamage(5))
	if current, _, _ := a.hp(t, "Goblin"); current >= 40-5 {
		t.Errorf("the goblin's hit points = %d, want the hit's and the mark's damage taken", current)
	}
}
