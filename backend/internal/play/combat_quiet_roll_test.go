package play

import (
	"slices"
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The area has one damage roll: a kept save answered after it takes that roll. These tests need the database
// (MEURPG_TEST_DATABASE_URL).

// areaAt casts the spell as an area on the Goblin and the hidden creature, 65 feet away (the lich's Counterspell reaches 60),
// both failing the save, and returns the master's window.
func areaAt(t *testing.T, a *armed, spell string, slot int32) *playv1.ReactionWindow {
	t.Helper()
	a.put(t, "Goblin", 18, 5)
	a.put(t, "Draco", 19, 5)
	a.h.roller.queue(1, 1)
	if _, err := a.cast(t, a.ana, a.get(t, a.master), "Pensantus", spell, slotOfLevel(slot), nil, func(r *playv1.CastSpellRequest) {
		r.Area = &playv1.CastSpellRequest_Origin{Origin: at(18, 5)}
	}); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	w := a.windowOf(t, a.master, resistKind)
	if w == nil || !w.GetHoldsNothing() {
		t.Fatalf("window = %v, want one that holds nothing", w)
	}
	return w
}

// rollGoblins rolls the damage of the Goblin's pending damage of the type, as the caster's player.
func (a *armed) rollGoblins(t *testing.T, damageType string, roll func(*playv1.RollDamageRequest)) {
	t.Helper()
	for _, p := range a.mustOptions(t, a.master, a.get(t, a.master), "Pensantus").GetPendingDamages() {
		if p.GetTargetId() == a.id(t, "Goblin") && p.GetDamageTypeKey() == damageType {
			a.mustDamage(t, a.ana, a.get(t, a.master), p.GetId(), roll)
			return
		}
	}
	t.Fatalf("no %s damage of the Goblin to roll", damageType)
}

// landed counts the pending damages of the creature and type that are applied with the roll's total and the amount.
func (a *armed) landed(t *testing.T, label, damageType string, total, amount int, half bool) int {
	t.Helper()
	return a.count(t, `SELECT count(*) FROM pending_damages WHERE target_id = $1 AND damage_type = $2
		AND status = 'applied' AND roll_total = $3 AND amount = $4 AND half = $5`, a.id(t, label), damageType, total, amount, half)
}

func (a *armed) waiting(t *testing.T, label string) int {
	t.Helper()
	return a.count(t, `SELECT count(*) FROM pending_damages WHERE target_id = $1 AND status = 'awaiting_roll'`, a.id(t, label))
}

const fire = "damage-type:fire"

func TestQuietSave_AnAnswerAfterTheRollTakesIt(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		roll          func(*playv1.RollDamageRequest)
		use           bool
		total, amount int
	}{
		// The lich resists neither fire nor what the spell deals: eight dice of 3, or the sum typed.
		{"a failed save takes the whole roll", inAppDamage, false, 24, 24},
		{"a resisted save takes half", inAppDamage, true, 24, 12},
		{"typed dice", typedDamage(31), false, 31, 31},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, e := quietFightAgainst(t, lichKey, []string{"Draco"}, "Draco")
			w := areaAt(t, a, fireball, 3)
			a.h.roller.queue(3, 3, 3, 3, 3, 3, 3, 3)
			a.rollGoblins(t, fire, tc.roll)
			if tc.use {
				a.mustResist(t, w, "Draco")
			} else {
				a.mustResist(t, w)
			}
			if n := a.landed(t, "Draco", fire, tc.total, tc.amount, tc.use); n != 1 || a.waiting(t, "Draco") != 0 {
				t.Errorf("landed = %d, waiting = %d; want 1 and 0", n, a.waiting(t, "Draco"))
			}
			a.wantLineDamage(t, e, "Draco", tc.total, tc.amount)
		})
	}
}

// wantLineDamage checks the creature's damage on the line of the cast, as the master reads it.
func (a *armed) wantLineDamage(t *testing.T, e *playv1.Encounter, label string, total, amount int) {
	t.Helper()
	targets := spellEntry(t, a.log(t, a.master, e)).GetSpell().GetTargets()
	i := lineTargetOf(targets, a.id(t, label))
	if i < 0 {
		t.Fatalf("targets = %v, want %s", targets, label)
	}
	if d := targets[i].GetDamage(); d.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED ||
		int(d.GetAmount()) != amount || int(d.GetRoll().GetTotal()) != total {
		t.Errorf("the line's damage = %v, want %d of %d applied", d, amount, total)
	}
}

// Ice Storm deals two types, each with its roll: the type rolled lands with the answer, halved by the lich's resistance to
// cold, and the other waits for its roll.
func TestQuietSave_EachDamageTypeTakesItsOwnRoll(t *testing.T) {
	t.Parallel()
	const cold, bludgeoning = "damage-type:cold", "damage-type:bludgeoning"
	a, _ := quietFightAgainst(t, lichKey, []string{"Draco"}, "Draco")
	w := areaAt(t, a, "spell:ice-storm", 4)
	a.h.roller.queue(3, 3, 3, 3)
	a.rollGoblins(t, cold, inAppDamage)
	a.mustResist(t, w)
	if n := a.landed(t, "Draco", cold, 12, 6, false); n != 1 || a.waiting(t, "Draco") != 1 {
		t.Fatalf("cold landed = %d, waiting = %d; want 1 and 1", n, a.waiting(t, "Draco"))
	}
	a.h.roller.queue(5, 5)
	a.rollGoblins(t, bludgeoning, inAppDamage)
	if a.waiting(t, "Draco") != 0 {
		t.Errorf("waiting = %d after the other type's roll, want 0", a.waiting(t, "Draco"))
	}
}

func TestQuietSave_ARollTakenBackIsNotTaken(t *testing.T) {
	t.Parallel()
	a, e := quietFightAgainst(t, lichKey, []string{"Draco"}, "Draco")
	w := areaAt(t, a, fireball, 3)
	a.h.roller.queue(3, 3, 3, 3, 3, 3, 3, 3)
	a.rollGoblins(t, fire, inAppDamage)
	a.undoLast(t, e)
	a.mustResist(t, w)
	if got := a.waiting(t, "Draco"); got != 1 {
		t.Fatalf("waiting = %d, want Draco's", got)
	}
	a.h.roller.queue(2, 2, 2, 2, 2, 2, 2, 2)
	a.rollGoblins(t, fire, inAppDamage)
	if n := a.landed(t, "Draco", fire, 16, 16, false); n != 1 {
		t.Errorf("Draco's damage with the next roll = %d rows, want 1", n)
	}
}

func lineTargetOf(targets []*playv1.CombatLogSpellTarget, id string) int {
	return slices.IndexFunc(targets, func(t *playv1.CombatLogSpellTarget) bool { return t.GetTargetId() == id })
}

// A window that the answer's damage opens on a creature the caster does not see holds nothing either.
func TestQuietSave_TheSaveTheAnswerAsksHoldsNothing(t *testing.T) {
	t.Parallel()
	a, e := quietFightAgainst(t, lichKey, []string{"Draco"}, "Draco")
	a.concentrate(t, "Draco", webSpell)
	w := areaAt(t, a, fireball, 3)
	a.h.roller.queue(3, 3, 3, 3, 3, 3, 3, 3)
	a.rollGoblins(t, fire, inAppDamage)
	a.mustResist(t, w)
	save := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	if save == nil || !save.GetHoldsNothing() {
		t.Fatalf("window = %v, want a concentration save that holds nothing", save)
	}
	for _, u := range []*user{a.master, a.ana, a.caio} {
		if wait := a.get(t, u).GetReactionWait(); wait != nil {
			t.Errorf("a wait %v, want none", wait)
		}
	}
	for _, u := range []*user{a.ana, a.caio} {
		if got := a.windows(t, u); len(got) != 0 {
			t.Errorf("a player reads the windows %v", got)
		}
	}
	a.mustEndTurn(t, a.ana, e)
	a.mustEndTurn(t, a.master, e)
	if _, err := a.resolveConcentration(t, a.master, e, save.GetId(), concentrationFace(1)); err != nil {
		t.Fatalf("ResolveConcentrationSave() error = %v", err)
	}
	if got := byLabel(t, a.get(t, a.master), "Draco").GetConcentrationSpell(); got != "" {
		t.Errorf("Draco concentrates on %q after the failed save, want nothing", got)
	}
}
