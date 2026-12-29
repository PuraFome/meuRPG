package play

import (
	"testing"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The master's "Desfazer" of a turn's end gives back what the areas did to whoever started or ended a turn in them.

func TestUndoTurnEnd_WhatAnAreaDidComesBack(t *testing.T) {
	t.Parallel()
	for name, run := range map[string]func(t *testing.T) (*cave, *playv1.Encounter, string){
		"a beam on an NPC that starts there": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := druidCave(t)
			e := c.zoneFight(t)
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(7, 7), nil)
			e = c.passTo(t, e, "Brisa")
			return c, e, `SELECT count(*) FROM session_events WHERE kind = 'spell_zone_triggered'`
		},
		"a beam that drops the creature that starts there": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := druidCave(t)
			e := c.zoneFight(t)
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(7, 7), nil)
			c.execSQL(t, `UPDATE combatants SET hp_current = 1 WHERE id = $1`, c.id(t, "Ogro"))
			e = c.passTo(t, e, "Brisa")
			return c, e, `SELECT count(*) FROM combatants WHERE defeated`
		},
		"a beam that asks a player's save": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := druidCave(t)
			e := c.zoneFight(t)
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(12, 7), nil)
			return c, e, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`
		},
		"a web that asks a player's save": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := zoneCave(t)
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			c.put(t, "Brisa", 17, 7)
			c.mustCastArea(t, c.ana, "Pensantus", webKey, slotOfLevel(2), at(17, 7), nil)
			return c, e, `SELECT count(*) FROM reaction_windows WHERE status = 'open'`
		},
		"a beam on a hidden NPC that starts there": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := druidCave(t)
			e := c.zoneFight(t)
			c.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, c.id(t, "Ogro"))
			c.mustCastArea(t, c.caio, "Toren", moonbeamKey, slotOfLevel(2), at(7, 7), nil)
			e = c.passTo(t, e, "Brisa")
			return c, e, `SELECT count(*) FROM session_events WHERE kind = 'spell_zone_triggered'`
		},
		"damage that waits for the master": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := zoneCave(t)
			e := c.zoneFight(t)
			c.castSpiritGuardians(t, 3)
			c.put(t, "Ogro", 6, 7)
			e = c.passTo(t, e, "Brisa")
			return c, e, `SELECT count(*) FROM pending_damages`
		},
		"grease on an NPC that ends its turn there": func(t *testing.T) (*cave, *playv1.Encounter, string) {
			t.Helper()
			c := greaseCave(t)
			e := c.passTo(t, c.zoneFight(t), "Pensantus")
			c.mustCastArea(t, c.ana, "Pensantus", greaseKey, slotOfLevel(1), at(17, 7), nil)
			c.put(t, "Ogro", 17, 7)
			e = c.passTo(t, e, "Ogro")
			return c, e, `SELECT count(*) FROM session_events WHERE kind = 'spell_zone_triggered' AND payload->'lasting'->>'reason' = 'zone_end'`
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e, written := run(t)
			w := newUndoWatch(t, c.armed)
			before := w.picture(t)
			n := c.countOf(t, written)
			c.mustEndTurnRaw(t, e)
			if c.countOf(t, written) <= n {
				t.Fatalf("the last end added nothing to %q: the case is not the one under test", written)
			}
			theLastEndGoesBack(t, c.armed, e, w, before)
		})
	}
}

// What an end of turn says the areas did keeps no action: the next creature's used one is in the turn it goes back to.
func TestUndoTurnEnd_AnUsedActionComesBackWithTheTurn(t *testing.T) {
	t.Parallel()
	a, e := turnsFight(t)
	a.execSQL(t, `UPDATE combatants SET action_used = true WHERE id = $1`, a.id(t, "Pensantus"))
	theEndGoesBack(t, a, e, newUndoWatch(t, a))
	a.wantWritten(t, `SELECT count(*) FROM session_events WHERE kind = 'turn_ended' AND NOT payload ? 'zone_move'`)
}
