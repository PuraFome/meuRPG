package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The second creature of a weapon cantrip (#868): Toren (fighter 5, wizard 1: character level 6) hits the goblin,
// with Pensantus, his ally, next to it. The spell adds 1d8 + the modifier (3) of fire within 5 ft.

func secondFight(t *testing.T) (*armed, *playv1.Encounter, *playv1.PendingDamage) {
	t.Helper()
	a, e := cantripFightWith(t, &rulesv1.TableSpellWeaponAttack{Second: &rulesv1.TableSpellSecondCreature{
		WithinFt: 5, Damage: &rulesv1.TableSpellTierDamage{DamageTypeKey: "damage-type:fire", PerTier: "1d8", AddsModifier: true},
	}})
	a.moveTo(t, e, "Pensantus", 5, 3)
	hit := a.mustAttack(t, a.caio, e, "Toren", emberKey+"@equipment:dagger", "Goblin", d20(15))
	return a, e, hit.GetPendingDamage()
}

func second(id string) func(*playv1.RollDamageRequest) {
	return func(r *playv1.RollDamageRequest) { inAppDamage(r); r.SecondTargetId = id }
}

func TestTheSecondCreaturesAreListedWithTheHit(t *testing.T) {
	t.Parallel()
	a, e, p := secondFight(t)
	list := p.GetSecondCreatures()
	if len(list) != 1 || list[0].GetCombatantId() != a.id(t, "Pensantus") || !list[0].GetAlly() || !list[0].GetPlayer() {
		t.Fatalf("second creatures = %v, want Pensantus, an ally", list)
	}
	if d := p.GetSecondDice(); d.GetDiceCount() != 1 || d.GetDiceSides() != 8 || d.GetBonus() != 3 || p.GetSecondWithinFt() != 5 {
		t.Errorf("second dice = %v within %d, want 1d8 + 3 within 5", d, p.GetSecondWithinFt())
	}
	if got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()[0].GetSecondCreatures(); len(got) != 1 {
		t.Errorf("after a reload: second creatures = %v", got)
	}
}

func TestASecondTargetNotOnTheListIsRefusedAsNoCombatant(t *testing.T) {
	t.Parallel()
	a, e, p := secondFight(t)
	for name, id := range map[string]string{"the target": p.GetTargetId(), "far": a.id(t, "Brisa"), "the attacker": a.id(t, "Toren")} {
		_, err := a.damage(t, a.caio, e, p.GetId(), second(id))
		if connect.CodeOf(err) != connect.CodeNotFound {
			t.Errorf("%s: error = %v, want not found", name, err)
		}
	}
	if got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages(); len(got) != 1 || got[0].GetRoll() != nil {
		t.Errorf("after the refusals: %v, want the damage still to roll", got)
	}
}

// The second creature is a player's character: its damage waits for the master, apart from the hit's, never below 0.
func TestTheSecondCreaturesDamageIsARowOfItsOwnThatWaits(t *testing.T) {
	t.Parallel()
	a, e, p := secondFight(t)
	a.h.roller.queue(3, 5)
	res := a.mustDamage(t, a.caio, e, p.GetId(), second(a.id(t, "Pensantus")))
	others := res.GetCastPendingDamages()
	if len(others) != 1 {
		t.Fatalf("other damages = %v, want the second creature's", others)
	}
	o := others[0]
	if o.GetAmount() != 8 || o.GetStatus() != playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED || o.GetDamageTypeKey() != "damage-type:fire" {
		t.Errorf("the second damage = %v, want 1d8 (5) + 3 of fire, waiting", o)
	}
	// A table's spell keeps its whole key, "@mesa" and all: it is what names it.
	if o.GetAttackKey() != emberKey {
		t.Errorf("the second damage's key = %q, want the spell's %q", o.GetAttackKey(), emberKey)
	}
	line := a.readiedLines(t, a.caio, e, playv1.CombatLogKind_COMBAT_LOG_KIND_ATTACK)[0].GetSecondCreature()
	if line.GetTargetLabel() != "Pensantus" || line.GetDamage().GetAmount() != 8 {
		t.Errorf("the line's second creature = %v", line)
	}
	a.mustUndo(t, e)
	if got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages(); len(got) != 1 || got[0].GetRoll() != nil {
		t.Errorf("after the undo: %v, want only the hit's, still to roll", got)
	}
}

// A large creature whose stored square is out of the distance and whose space is within it is listed and accepted.
func TestASecondTargetIsMeasuredFromItsWholeSpace(t *testing.T) {
	t.Parallel()
	a, e, _ := secondFight(t)
	a.moveTo(t, e, "Brisa", 4, 1)
	if _, err := a.h.pool.Exec(t.Context(), `UPDATE combatants SET size = 'large' WHERE id = $1`, a.id(t, "Brisa")); err != nil {
		t.Fatalf("make Brisa large: %v", err)
	}
	p := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()[0]
	var listed []string
	for _, c := range p.GetSecondCreatures() {
		listed = append(listed, c.GetCombatantId())
	}
	if !slices.Contains(listed, a.id(t, "Brisa")) {
		t.Fatalf("second creatures = %v, want Brisa, whose space is next to the goblin", p.GetSecondCreatures())
	}
	a.h.roller.queue(3, 5)
	if got := a.mustDamage(t, a.caio, e, p.GetId(), second(a.id(t, "Brisa"))).GetCastPendingDamages(); len(got) != 1 {
		t.Errorf("other damages = %v, want the second creature's", got)
	}
}

// A character at 0 hit points is not standing (#868): the list leaves it out, and picking it is refused as a
// combatant that does not exist.
func TestACharacterAtZeroHitPointsIsNoSecondCreature(t *testing.T) {
	t.Parallel()
	a, e, p := secondFight(t)
	a.correct(t, a.pens, hpIs(0))
	got := a.mustOptions(t, a.caio, e, "Toren").GetPendingDamages()
	if len(got) != 1 || len(got[0].GetSecondCreatures()) != 0 {
		t.Fatalf("pending damages = %v, want one with no second creature", got)
	}
	_, err := a.damage(t, a.caio, e, p.GetId(), second(a.id(t, "Pensantus")))
	if connect.CodeOf(err) != connect.CodeNotFound {
		t.Errorf("a pick of the fallen: error = %v, want not found", err)
	}
}
