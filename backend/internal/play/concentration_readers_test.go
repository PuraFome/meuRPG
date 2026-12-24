package play

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// The end of a concentration, told player by player: who gets the hint, and whose read of the combat is not the same after
// it. These need the database.

// wantTold runs the step and checks, for the three players, who is told the combat changed (told, by name) and whose read
// of it, the revision apart, is another (differs).
func (a *armed) wantTold(t *testing.T, told, differs string, step func()) {
	t.Helper()
	players := map[string]*user{"caio": a.caio, "ana": a.ana, "bia": a.bia}
	read := func(u *user) *playv1.Encounter {
		e := a.get(t, u)
		e.Revision = 0
		return e
	}
	before := map[string]*playv1.Encounter{}
	for name, u := range players {
		before[name] = read(u)
	}
	a.wantPlayersHeard(t, told, step)
	for name, u := range players {
		if after := read(u); !proto.Equal(before[name], after) != strings.Contains(differs, name) {
			t.Errorf("%s reads %v before and %v after, want another read for: %q", name, before[name], after, differs)
		}
	}
}

// endedCase is what the concentration holds, what else the case sets on its target ($1), and who is told of its end.
type endedCase struct {
	h             toldHolding
	sql           []string
	told, differs string
}

const (
	paralyzedByIt = `UPDATE combatants SET conditions = '{condition:paralyzed}', effect_conditions = '{condition:paralyzed}' WHERE id = $1`
	// paralyzedByAnother is a second effect, of no concentration, that gives the same condition.
	paralyzedByAnother = `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, player_visible, audience, condition_keys)
		SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:hold-monster', 'spell', 'until_dismissed', false, false, 'all', '{condition:paralyzed}' FROM combatants WHERE id = $1`
	withArmorBonus = `WITH bonus AS (UPDATE combatant_states SET modifiers = '[{"kind":"ac_bonus","value":2}]' WHERE combatant_id = $1) UPDATE combatants SET effect_ac_bonus = 2 WHERE id = $1`
)

var endedCases = map[string]endedCase{
	"its owner's alone, on a character": {h: toldHolding{target: "Toren", visible: true, audience: "owner"}, told: "caio", differs: "caio"},
	"everybody's, on a character": {
		h: toldHolding{target: "Toren", visible: true, condition: "condition:paralyzed"}, sql: []string{paralyzedByIt},
		told: everyPlayer, differs: everyPlayer,
	},
	"everybody's, on a creature in sight": {
		h: toldHolding{target: "Draco", visible: true, condition: "condition:paralyzed"}, sql: []string{paralyzedByIt},
		told: everyPlayer, differs: everyPlayer,
	},
	// A condition with an outward sign: the rolls of everyone who sees the creature change, its card is the owner's.
	"the master's, with an outward condition, on a character": {
		h: toldHolding{target: "Toren", condition: "condition:paralyzed"}, sql: []string{paralyzedByIt},
		told: everyPlayer, differs: "caio",
	},
	"the master's, with an outward condition, on a creature": {
		h: toldHolding{target: "Draco", condition: "condition:paralyzed"}, sql: []string{paralyzedByIt},
		told: everyPlayer,
	},
	"a condition another effect gives too, on a creature": {
		h: toldHolding{target: "Draco", condition: "condition:paralyzed"}, sql: []string{paralyzedByIt, paralyzedByAnother},
	},
	"the master's, with no number, on a character": {h: toldHolding{target: "Toren"}},
	"the master's, with a number, on a character": {
		h: toldHolding{target: "Toren"}, sql: []string{withArmorBonus}, told: "caio", differs: "caio",
	},
	"everybody's, a condition with no sign, on a creature": {h: toldHolding{target: "Draco", visible: true, condition: "condition:charmed"}},
}

func TestTheEndOfAHeldEffectIsToldPlayerByPlayer(t *testing.T) {
	t.Parallel()
	for name, tc := range endedCases {
		for _, road := range []string{"an asked save", "an answered save", "a condition", "hit points at zero", "the master ends it", "the master ends it with the conditions"} {
			t.Run(road+", "+name, func(t *testing.T) {
				t.Parallel()
				r := concentrationRoads[road]
				a, e := toldFight(t, r.caster, tc.h)
				for _, sql := range tc.sql {
					a.execSQL(t, sql, a.id(t, tc.h.target))
				}
				end := r.end(t, a, e)
				a.wantTold(t, tc.told, tc.differs, end)
			})
		}
		t.Run("the undo of an asked save, "+name, func(t *testing.T) {
			t.Parallel()
			a, e := toldFight(t, "Goblin", tc.h)
			for _, sql := range tc.sql {
				a.execSQL(t, sql, a.id(t, tc.h.target))
			}
			concentrationRoads["an asked save"].end(t, a, e)()
			a.wantTold(t, tc.told, tc.differs, func() { a.mustUndo(t, a.get(t, a.master)) })
		})
	}
}

// On a map with the fog of war, only Pensantus's player sees the Capitão (darkvision, 11 squares away in the dark).
func TestTheEndInTheDarkIsToldToWhoSeesTheCreature(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ caster, target string }{
		"the creature it is on":  {"Goblin 1", "Capitão Goblin"},
		"the creature that held": {"Capitão Goblin", ""},
	} {
		fight := func(t *testing.T) (*fogCave, *playv1.Encounter) {
			t.Helper()
			f := newFogCave(t)
			f.fight(t)
			f.stage(t)
			f.concentrate(t, tc.caster, "spell:hold-person")
			if tc.target != "" {
				f.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, f.id(t, tc.caster))
				f.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id, player_visible, audience, condition_keys)
					SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:hold-person', 'spell', 'concentration', true, $2, true, 'all', '{condition:paralyzed}' FROM combatants WHERE id = $1`,
					f.id(t, tc.target), f.id(t, tc.caster))
				f.execSQL(t, paralyzedByIt, f.id(t, tc.target))
			}
			e := f.get(t, f.master)
			return f, e
		}
		ask := func(t *testing.T, f *fogCave, e *playv1.Encounter) {
			t.Helper()
			f.h.roller.queue(1)
			if _, err := f.askConcentration(t, f.master, e, tc.caster, 30, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
		}
		t.Run("an asked save, "+name, func(t *testing.T) {
			t.Parallel()
			f, e := fight(t)
			f.wantTold(t, "ana", "ana", func() { ask(t, f, e) })
		})
		t.Run("its undo, "+name, func(t *testing.T) {
			t.Parallel()
			f, e := fight(t)
			ask(t, f, e)
			f.wantTold(t, "ana", "ana", func() { f.mustUndo(t, f.get(t, f.master)) })
		})
		t.Run("a condition, "+name, func(t *testing.T) {
			t.Parallel()
			f, e := fight(t)
			f.wantTold(t, "ana", "ana", func() { f.setConditions(t, e, tc.caster, "condition:incapacitated") })
		})
	}
}
