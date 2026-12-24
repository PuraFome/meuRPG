package play

import (
	"testing"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
)

// A concentration a character carries into a running fight (RN-19, RN-22). These tests need the database.

// The carried cast loses the rounds its caster fought, not those the fight ran before it came in.
func TestLateJoinACarriedSpellLosesTheRoundsFoughtSinceItCameIn(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren})
	e := a.lateParty(t)
	a.setRound(t, e, 5)
	a.mustJoinLate(t, e, a.bri)
	if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM combatant_states WHERE source_key = $1`, blessKey); err != nil {
		t.Fatalf("drop the effects: %v", err)
	}
	a.setRound(t, e, 8)
	a.endCombat(t, e)
	if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != 42 {
		t.Errorf("Bless has %d seconds left, want 42: three rounds since Brisa came in", got)
	}
}

// Coming into the fight at 0 hit points is no drop: the character is prone and no line says it fell.
func TestLateJoinACharacterAt0IsProneWithNoLineOfAFall(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.hurt(t, a.bri, 0)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.wantProne(t, "Brisa", true)
	a.wantFell(t, e)
}
