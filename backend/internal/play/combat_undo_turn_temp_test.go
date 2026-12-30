package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The temporary hit points the master's "Desfazer" of a turn's end writes back are those from before the end, whatever
// wrote them after it: damage that takes some first, then the effect that gave them ending.

// heroismUntil adds Heroism on label, to end at the start of anchor's turn of the round, and gives it 20 temporary hit points.
func heroismUntil(t *testing.T, a *armed, e *playv1.Encounter, label, anchor string, round int32) {
	t.Helper()
	a.mustAddEffect(t, e, heroismSpell, []string{label}, withCaster(t, a, "Pensantus"))
	a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = $1, ends_phase = 'start_of_turn', ends_round = $2 WHERE kind = 'effect' AND source_key = $3`,
		a.id(t, anchor), round, heroismSpell)
	a.execSQL(t, `UPDATE combatants SET hp_temp = 20 WHERE id = $1 AND kind = 'npc'`, a.id(t, label))
	a.execSQL(t, `UPDATE character_vitals v SET hit_points_temporary = 20 FROM combatants c WHERE c.id = $1 AND v.character_id = c.character_id AND c.kind = 'player'`, a.id(t, label))
}

// burnsAtEnd puts on label an effect that deals 1d4 of fire as its clock runs out at the end of its own turn.
func burnsAtEnd(t *testing.T, a *armed, e *playv1.Encounter, label string) {
	t.Helper()
	a.mustAddEffect(t, e, holdPerson, []string{label}, a.rounds(t, 1, label))
	a.execSQL(t, `UPDATE combatant_states SET ends_combatant_id = combatant_id, ends_phase = 'end_of_turn', ends_round = 1, end_save_ability = NULL, start_save_ability = NULL,
		trigger_dice = '1d4', trigger_damage_type = 'damage-type:fire', trigger_max_triggers = 1 WHERE kind = 'effect' AND source_key = $1`, holdPerson)
}

func TestUndoTurnEnd_TemporaryHitPointsAreThoseFromBeforeTheEnd(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T){
		"a creature's, an effect's damage": func(t *testing.T) {
			t.Helper()
			a, e := turnsFight(t)
			e = a.passTo(t, e, "Goblin")
			burnsAtEnd(t, a, e, "Goblin")
			heroismUntil(t, a, e, "Goblin", "Toren", 2)
			theEndGoesBack(t, a, e, newUndoWatch(t, a))
		},
		"a character's, an effect's damage": func(t *testing.T) {
			t.Helper()
			a, e := turnsFight(t)
			burnsAtEnd(t, a, e, "Toren")
			heroismUntil(t, a, e, "Toren", "Pensantus", 1)
			theEndGoesBack(t, a, e, newUndoWatch(t, a))
		},
		"a creature's, an area's damage":  func(t *testing.T) { t.Helper(); beamOnAGiftedOne(t, "Ogro") },
		"a character's, an area's damage": func(t *testing.T) { t.Helper(); beamOnAGiftedOne(t, "Brisa") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			run(t)
		})
	}
}

// Moonbeam stands on label, which starts its turn in it as its Heroism ends.
func beamOnAGiftedOne(t *testing.T, label string) {
	t.Helper()
	c := druidCave(t)
	e := c.zoneFight(t)
	c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(7, 7), nil)
	if label != "Ogro" {
		c.execSQL(t, `UPDATE combatants SET grid_col = 20, grid_row = 2 WHERE label = 'Ogro'`)
		c.execSQL(t, `UPDATE combatants SET grid_col = 7, grid_row = 7 WHERE label = $1`, label) // placed by hand: nothing catches it yet
	}
	heroismUntil(t, c.armed, e, label, label, 1)
	if label != "Ogro" {
		e = c.passTo(t, e, "Ogro")
	}
	theEndGoesBack(t, c.armed, e, newUndoWatch(t, c.armed))
}
