package play

import (
	"cmp"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// Who the end of a hidden creature's concentration is told to. These need the database.

// everyPlayer names the three players, as the tests write who is told.
const everyPlayer = "caio ana bia"

// toldHolding is whom the concentration has an effect on, and whether the players read it.
type toldHolding struct {
	target              string // "" for nobody
	visible             bool
	told                string // the players told, by name
	condition, audience string // the condition the effect leaves and who reads it ("" for none, and for all)
	hidden              bool   // the target is hidden
}

var toldCases = map[string]toldHolding{
	"an effect on a character":                    {target: "Toren", visible: true, told: everyPlayer},
	"an effect on a creature":                     {target: "Draco", visible: true, told: everyPlayer},
	"an effect the master alone reads, on an NPC": {target: "Draco"},
	"nothing held":                                {},
}

// toldFight is closeFight with a second creature in sight (Draco) and one with Legendary Resistance (Dragão), the caster
// hidden and concentrating, holding what h says.
func toldFight(t *testing.T, caster string, h toldHolding) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCasters(t)
	e := a.closeFight(t)
	for _, name := range []string{"Draco", "Dragão"} {
		a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
			r.CreatureKey, r.Count, r.Name, r.Hidden = adultRedDragon, 1, name, new(false)
		})
	}
	a.concentrate(t, caster, "spell:hold-person")
	a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, caster))
	if h.target != "" {
		a.execSQL(t, `INSERT INTO combatant_states (encounter_id, combatant_id, kind, started_round, created_at, group_id, source_key, source_kind, duration_kind, concentration, source_id, player_visible, audience, condition_keys)
			SELECT encounter_id, id, 'effect', 1, now(), gen_random_uuid(), 'spell:hold-person', 'spell', 'concentration', true, $2, $3, $4, array_remove(ARRAY[$5::text], '') FROM combatants WHERE id = $1`,
			a.id(t, h.target), a.id(t, caster), h.visible, cmp.Or(h.audience, "all"), h.condition)
		if h.hidden {
			a.execSQL(t, `UPDATE combatants SET hidden = true WHERE id = $1`, a.id(t, h.target))
		}
	}
	e = a.get(t, a.master)
	return a, e
}

// wantPlayersHeard runs the step and checks which of the three players are told the combat changed.
func (a *armed) wantPlayersHeard(t *testing.T, want string, step func()) {
	t.Helper()
	streams := a.listen(t)
	step()
	heard := a.heard(t, streams)
	for _, name := range strings.Fields(everyPlayer) {
		_, after, _ := strings.Cut(heard, name+"[")
		got, _, _ := strings.Cut(after, "]")
		if told := strings.Contains(got, "EncounterChanged"); told != strings.Contains(want, name) {
			t.Errorf("the hints = %s, want the players told: %q", heard, want)
		}
	}
}

// concentrationRoad is one way a concentration ends: who concentrates, and the step that ends it.
type concentrationRoad struct {
	caster string
	end    func(t *testing.T, a *armed, e *playv1.Encounter) func()
}

var concentrationRoads = map[string]concentrationRoad{
	"an asked save": {"Goblin", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		return func() {
			a.h.roller.queue(1)
			if _, err := a.askConcentration(t, a.master, e, "Goblin", 10, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
		}
	}},
	"an answered save": {"Dragão", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		if _, err := a.askConcentration(t, a.master, e, "Dragão", 100, newKey()); err != nil {
			t.Fatalf("AskConcentrationSave() error = %v", err)
		}
		w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
		return func() {
			if _, err := a.resolveConcentration(t, a.master, e, w.GetId(), concentrationFace(1)); err != nil {
				t.Fatalf("ResolveConcentrationSave() error = %v", err)
			}
		}
	}},
	"a condition": {"Goblin", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		return func() { a.setConditions(t, e, "Goblin", "condition:incapacitated") }
	}},
	"hit points at zero": {"Goblin", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		return func() { a.adjustForDC(t, e, "Goblin", newKey(), damageHP(500)) }
	}},
	"the master ends it with the conditions": {"Goblin", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		return func() {
			if _, err := a.conditions(t, a.master, e, "Goblin", nil, false, true); err != nil {
				t.Fatalf("SetCombatantConditions() error = %v", err)
			}
		}
	}},
	"the master ends it": {"Goblin", func(t *testing.T, a *armed, e *playv1.Encounter) func() {
		t.Helper()
		return func() {
			if _, err := a.master.combat.EndConcentration(t.Context(), connect.NewRequest(&playv1.EndConcentrationRequest{
				CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Goblin"), IdempotencyKey: newKey(),
			})); err != nil {
				t.Fatalf("EndConcentration() error = %v", err)
			}
		}
	}},
}

func TestAnEndedConcentrationTellsWhoItChanges(t *testing.T) {
	t.Parallel()
	for road, tc := range concentrationRoads {
		for name, h := range toldCases {
			t.Run(road+", "+name, func(t *testing.T) {
				t.Parallel()
				tc.run(t, h)
			})
		}
	}
}

func (r concentrationRoad) run(t *testing.T, h toldHolding) {
	t.Helper()
	a, e := toldFight(t, r.caster, h)
	a.wantPlayersHeard(t, h.told, r.end(t, a, e))
	if got := a.concentratingOn(t, r.caster); got != "" {
		t.Errorf("%s concentrates on %q, want nothing", r.caster, got)
	}
}

func TestUndoOfAnAskedSaveTellsWhoItChanges(t *testing.T) {
	t.Parallel()
	for name, h := range toldCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := toldFight(t, "Goblin", h)
			a.h.roller.queue(1)
			if _, err := a.askConcentration(t, a.master, e, "Goblin", 10, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
			a.wantPlayersHeard(t, h.told, func() { a.mustUndo(t, a.get(t, a.master)) })
			if got := a.concentratingOn(t, "Goblin"); got == "" {
				t.Error("the undo left no concentration")
			}
		})
	}
}

// A save that waits on a hidden creature changes nothing a player reads, and neither does taking it back or keeping it. It
// closes with the creature that leaves.
func TestASaveAskedOfAHiddenCreatureThatWaits(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(t *testing.T, a *armed, e *playv1.Encounter){
		"taken back": func(t *testing.T, a *armed, _ *playv1.Encounter) {
			t.Helper()
			a.wantPlayersHeard(t, "", func() { a.mustUndo(t, a.get(t, a.master)) })
		},
		"the save is kept": func(t *testing.T, a *armed, e *playv1.Encounter) {
			t.Helper()
			w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
			a.wantPlayersHeard(t, "", func() {
				if _, err := a.resolveConcentration(t, a.master, e, w.GetId(), concentrationFace(20)); err != nil {
					t.Fatalf("ResolveConcentrationSave() error = %v", err)
				}
			})
		},
		"the creature leaves": func(t *testing.T, a *armed, e *playv1.Encounter) { // leaving is told on its own
			t.Helper()
			a.removeReactionCombatant(t, e, "Dragão")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := askedOfAHiddenCreature(t)
			end(t, a, e)
			if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) != nil {
				t.Error("the save still waits")
			}
		})
	}
}

// askedOfAHiddenCreature asks the save of a hidden creature that waits, and checks no player reads anything of it.
func askedOfAHiddenCreature(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a, e := toldFight(t, "Dragão", toldCases["an effect on a creature"])
	read := func() *playv1.Encounter {
		got := a.get(t, a.ana)
		got.Revision = 0
		return got
	}
	before := read()
	a.wantPlayersHeard(t, "", func() {
		if _, err := a.askConcentration(t, a.master, e, "Dragão", 10, newKey()); err != nil {
			t.Fatalf("AskConcentrationSave() error = %v", err)
		}
	})
	if after := read(); !proto.Equal(before, after) {
		t.Errorf("a player reads %v, want %v", after, before)
	}
	if a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE) == nil {
		t.Fatal("no save waits for the master")
	}
	return a, e
}

// A save that held the combat is told to everyone when it is answered, also when the creature has been marked hidden since it
// was asked and no player reads its wait any more.
func TestASaveThatHeldTheCombatIsToldWhenItCloses(t *testing.T) {
	t.Parallel()
	for name, hidden := range map[string]bool{"in sight": false, "marked hidden since": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := toldFight(t, "Dragão", toldHolding{})
			a.execSQL(t, `UPDATE combatants SET hidden = false WHERE id = $1`, a.id(t, "Dragão"))
			if _, err := a.askConcentration(t, a.master, e, "Dragão", 10, newKey()); err != nil {
				t.Fatalf("AskConcentrationSave() error = %v", err)
			}
			a.execSQL(t, `UPDATE combatants SET hidden = $2 WHERE id = $1`, a.id(t, "Dragão"), hidden)
			w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
			if reads := a.get(t, a.ana).GetReactionWait() != nil; reads == hidden {
				t.Fatalf("a player reads a wait = %v, want %v", reads, !hidden)
			}
			a.wantPlayersHeard(t, everyPlayer, func() {
				if _, err := a.resolveConcentration(t, a.master, e, w.GetId(), concentrationFace(20)); err != nil {
					t.Fatalf("ResolveConcentrationSave() error = %v", err)
				}
			})
			if got := a.get(t, a.ana).GetReactionWait(); got != nil {
				t.Errorf("a player still reads the wait %v", got)
			}
		})
	}
}

// An effect tells its end by what a player reads of the creature it was on.
func TestWhoReadsTheEndOfAnEffect(t *testing.T) {
	t.Parallel()
	for name, h := range map[string]toldHolding{
		"hidden by the master, with a condition, on an NPC":       {target: "Draco", condition: "condition:restrained", told: everyPlayer},
		"hidden by the master, with a condition unseen on an NPC": {target: "Draco", condition: "condition:charmed"},
		"read by its owner alone, on an NPC":                      {target: "Draco", visible: true, audience: "owner"},
		"hidden by the master, on a character":                    {target: "Toren"},
		"on a hidden creature":                                    {target: "Draco", visible: true, condition: "condition:restrained", hidden: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			concentrationRoads["a condition"].run(t, h)
		})
	}
}

// Of an answer given once the creature is shown, the players are told and read its line, whatever the save did.
func TestASaveAskedOfAHiddenCreatureAnsweredOnceItIsShown(t *testing.T) {
	t.Parallel()
	for name, face := range map[string]int32{"kept": 20, "failed": 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := askedOfAHiddenCreature(t)
			a.execSQL(t, `UPDATE combatants SET hidden = false WHERE id = $1`, a.id(t, "Dragão"))
			w := a.windowOf(t, a.master, playv1.ReactionKind_REACTION_KIND_CONCENTRATION_SAVE)
			before := a.logOf(t, a.ana, e)
			a.wantPlayersHeard(t, everyPlayer, func() {
				if _, err := a.resolveConcentration(t, a.master, e, w.GetId(), concentrationFace(face)); err != nil {
					t.Fatalf("ResolveConcentrationSave() error = %v", err)
				}
			})
			if after := a.logOf(t, a.ana, e); after == before {
				t.Errorf("a player's log has no line of the answer: %s", after)
			}
		})
	}
}

// areaHolding is who stands in the area a hidden creature's concentration keeps, and whether the players are told of its end.
type areaHolding struct {
	who   string // moved into the area; "" for nobody
	spell string // the area's, "" for Silence
	sql   string // what else holds of who
	told  string
}

var areaCases = map[string]areaHolding{
	"a character":                      {who: "Toren", told: "caio"},
	"a character, in another area":     {who: "Toren", spell: "spell:fog-cloud", told: "caio"},
	"a creature in sight":              {who: "Ogro"},
	"a hidden creature":                {who: "Ogro", sql: `UPDATE combatants SET hidden = true WHERE id = $1`},
	"a creature deafened by something": {who: "Ogro", sql: `UPDATE combatants SET conditions = ARRAY['condition:deafened'] WHERE id = $1`},
	"nobody":                           {},
}

// silencedFight has the hidden goblin concentrate on a Silence far from the party, with h inside it.
func silencedFight(t *testing.T, h areaHolding) (*cave, *playv1.Encounter) {
	t.Helper()
	return silencedFightIn(t, silenceCave(t), h)
}

// silencedFightIn is silencedFight on a silenceCave the test made.
func silencedFightIn(t *testing.T, c *cave, h areaHolding) (*cave, *playv1.Encounter) {
	t.Helper()
	c.castSilence(t, 20, 7)
	if h.who != "" {
		c.mustMove(t, c.master, h.who, 18, 7) // a big creature takes two squares a side: the goblin is at 20,7
	}
	goblin := c.id(t, "Goblin")
	c.execSQL(t, `UPDATE spell_zones SET owner_id = $2, spell_key = $3 WHERE encounter_id = $1`,
		c.get(t, c.master).GetId(), goblin, cmp.Or(h.spell, silenceKey))
	c.execSQL(t, `UPDATE combatants SET concentration_spell = NULL WHERE id = $1`, c.id(t, "Toren"))
	c.execSQL(t, `UPDATE combatants SET concentration_spell = $2, hidden = true WHERE id = $1`, goblin, cmp.Or(h.spell, silenceKey))
	if h.sql != "" {
		c.execSQL(t, h.sql, c.id(t, h.who))
	}
	e := c.get(t, c.master)
	return c, e
}

func TestAnEndedAreaTellsWhoStoodInIt(t *testing.T) {
	t.Parallel()
	for _, road := range []string{"an asked save", "a condition", "the master ends it"} {
		for name, h := range areaCases {
			t.Run(road+", "+name, func(t *testing.T) {
				t.Parallel()
				c, e := silencedFight(t, h)
				c.wantPlayersHeard(t, h.told, concentrationRoads[road].end(t, c.armed, e))
				if got := c.concentratingOn(t, "Goblin"); got != "" {
					t.Errorf("Goblin concentrates on %q, want nothing", got)
				}
			})
		}
	}
}

func TestUndoOfAnAskedSaveTellsWhoStandsInTheArea(t *testing.T) {
	t.Parallel()
	for name, h := range areaCases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, e := silencedFight(t, h)
			concentrationRoads["an asked save"].end(t, c.armed, e)()
			c.wantPlayersHeard(t, h.told, func() { c.mustUndo(t, c.get(t, c.master)) })
			if got := c.concentratingOn(t, "Goblin"); got == "" {
				t.Error("the undo left no concentration")
			}
		})
	}
}
