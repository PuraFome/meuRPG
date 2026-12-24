package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	campaignsv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/campaigns/v1"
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
	// What the master hides on a character is told to its owner alone; on the master's creature, to who sees it.
	"the master's, with an outward condition, on a character": {
		h: toldHolding{target: "Toren", condition: "condition:paralyzed"}, sql: []string{paralyzedByIt},
		told: "caio", differs: "caio",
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
		t.Run("the master ends it, "+name, func(t *testing.T) {
			t.Parallel()
			f, e := fight(t)
			f.wantTold(t, "ana", "ana", func() { f.endConcentrationOf(t, e, tc.caster) })
		})
	}
}

func (a *armed) endConcentrationOf(t *testing.T, e *playv1.Encounter, label string) {
	t.Helper()
	if _, err := a.master.combat.EndConcentration(t.Context(), connect.NewRequest(&playv1.EndConcentrationRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, label), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("EndConcentration(%s) error = %v", label, err)
	}
}

// The answer of the save that the late answer of a kept save opens ends a concentration that holds an effect on a
// character, read by its owner alone.
func TestTheEndByTheSaveOfALateAnswerOfAnOwnersEffectIsToldToItsOwner(t *testing.T) {
	t.Parallel()
	a, e := quietFightAgainst(t, blueDragon, []string{"Draco"}, "Draco")
	a.put(t, "Goblin", 11, 5)
	a.setRules(t, func(r *campaignsv1.TableRules) {
		r.HiddenAreaHits = campaignsv1.HiddenAreaHitRule_HIDDEN_AREA_HIT_RULE_KEEP_HIDDEN
	})
	a.concentrate(t, "Draco", "spell:hold-person")
	a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id, audience)
		SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:hold-person', 'spell', 'concentration', true, $2, 'owner' FROM combatants WHERE id = $1`,
		a.id(t, "Toren"), a.id(t, "Draco"))
	a.mustResist(t, fireballWithItsRoll(t, a))
	w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
	// A difficulty the creature's 1 does not reach.
	a.execSQL(t, `UPDATE reaction_windows SET trigger = jsonb_set(trigger::jsonb, '{taken}', '100') WHERE id = $1`, w.GetId())
	a.wantPlayersHeard(t, "caio", func() {
		if _, err := a.resolveConcentration(t, a.master, e, w.GetId(), concentrationFace(1)); err != nil {
			t.Fatalf("ResolveConcentrationSave() error = %v", err)
		}
	})
	if n := a.count(t, `SELECT count(*) FROM combatant_states WHERE source_id = $1 AND concentration`, a.id(t, "Draco")); n != 0 {
		t.Errorf("effects held after the answer = %d, want 0", n)
	}
}

// The creatures a concentration kept leave the combat with its end: who saw one is told, and nobody of a hidden one.
func TestTheEndOfASummonIsToldToWhoSawTheCreatures(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ sql, told string }{
		"seen":             {sql: `kind = 'player' AND label = 'Sálvia'`, told: everyPlayer},
		"marked as hidden": {sql: `kind = 'creature' OR label = 'Sálvia'`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := newBarkSummoners(t)
			e := a.toSalvia(t, a.summonersFight(t))
			if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
				t.Fatalf("CastSpell(Conjure Animals) error = %v", err)
			}
			a.execSQL(t, `UPDATE combatants SET hidden = true WHERE `+tc.sql)
			a.wantPlayersHeard(t, tc.told, func() { a.endConcentrationOf(t, e, "Sálvia") })
			for _, c := range a.get(t, a.master).GetCombatants() {
				if strings.HasPrefix(c.GetLabel(), "Lobo") {
					t.Errorf("%s is still in the combat", c.GetLabel())
				}
			}
		})
	}
}
