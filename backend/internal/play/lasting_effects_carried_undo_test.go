package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A spell cast before the fight and held in it, whose concentration ends as a turn ends: the master's "Desfazer" gives it all back, and
// the end of the fight still gives the concentration back to the cast (an end of turn closes no cast).

// An NPC cleric casts Bless on Toren and comes into the running fight concentrating on it.
func carriedBless(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, npc := npcCaster(t, "class:cleric", "subclass:life", blessKey)
	e := a.lateParty(t)
	a.showCombat(t)
	e = a.mustJoinLate(t, e, npc)
	a.wantWritten(t, `SELECT count(*) FROM spell_casts WHERE concentrating AND carried_encounter_id IS NOT NULL`)
	return a, e
}

func TestUndoTurnEnd_ASpellCarriedIntoTheFightComesBack(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"its effect runs out of time": func(t *testing.T, a *armed, _ *playv1.Encounter) {
			t.Helper()
			a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'end_of_turn', ends_round = 1 WHERE source_key = $2`,
				byLabel(t, a.get(t, a.master), current(a.get(t, a.master))).GetId(), blessKey)
		},
		"damage at its end takes the caster to 0": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			for current(a.get(t, a.master)) != "Acolyte" {
				a.pass(t)
			}
			// Heroism's row made into one that only burns: an effect that paralyzed the cleric would end its concentration by itself.
			a.mustAddEffect(t, e, heroismSpell, []string{"Acolyte"}, withCaster(t, a, "Toren"))
			a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = combatant_id, ends_phase = 'end_of_turn', ends_round = (SELECT round FROM encounters WHERE id = $1),
				trigger_dice = '1d4', trigger_damage_type = 'damage-type:fire', trigger_max_triggers = 1 WHERE source_key = $2`, e.GetId(), heroismSpell)
			a.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, a.id(t, "Acolyte"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := carriedBless(t)
			run(t, a, e)
			w := newUndoWatch(t, a)
			before := w.picture(t)
			a.mustEndTurn(t, a.master, e)
			a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'lasting_effect_ended' AND payload->'lasting'->>'key' = '`+blessKey+`'`)
			if err := a.undo(t, a.master, e, a.log(t, a.master, e).GetUndoableEventId()); err != nil {
				t.Fatalf("UndoLastAction(the end) error = %v", err)
			}
			if d := difference(before, w.picture(t)); len(d) != 0 {
				t.Errorf("after the undo the picture differs: %v", d)
			}
			a.wantWritten(t, `SELECT count(*) FROM spell_casts WHERE concentrating AND carried_encounter_id IS NOT NULL`)
			// The clocks the case wound down by hand are wound back, so that only the fight's end is left.
			a.execSQL(t, `UPDATE combatant_states SET ends_round = 10 WHERE source_key = $1`, blessKey)
			a.execSQL(t, `DELETE FROM combatant_states WHERE source_key = $1`, heroismSpell)
			a.endCombat(t, e)
			a.wantWritten(t, `SELECT count(*) FROM spell_casts WHERE concentrating AND carried_encounter_id IS NULL AND status = 'active'`)
		})
	}
}
