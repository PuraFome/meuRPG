package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The roads to being incapacitated that go through another action: a held cast, a spell on several creatures, a spell
// that drops to 0 hit points and a table spell outside a combat. These tests need the database.

const powerWordKill = "spell:power-word-kill"

// newBossFight is a combat where an enemy wizard of level 17 (first) and a goblin fight a party whose Pensantus has
// Counterspell. Brisa and the goblin stand near the wizard.
func newBossFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			abilities(10, 14, 12, 16, 10), nil, []string{fireBolt}, []string{counterspellSpell}, []string{counterspellSpell})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			abilities(10, 16, 14, 10, 16), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	spells := []string{sleepSpell, powerWordKill}
	id := a.master.bossCaster(t, a.campaignID, "Mago Sombrio", 17, []string{fireBolt}, spells, spells)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: id}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{20, 1},
		reveal:  []string{"Mago Sombrio", "Goblin"},
		at:      map[string][2]int32{"Mago Sombrio": {2, 5}, "Goblin": {3, 3}, "Pensantus": {5, 5}, "Toren": {9, 9}, "Brisa": {5, 8}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	return a, e
}

// bossCasts has the wizard cast at one creature, and Pensantus pass the Counterspell it asks her.
func (a *armed) bossCasts(t *testing.T, e *playv1.Encounter, spell string, slot int32, label string, edit func(*playv1.CastSpellRequest)) {
	t.Helper()
	if _, err := a.cast(t, a.master, e, "Mago Sombrio", spell, slotOfLevel(slot), a.at(t, label), edit); err != nil {
		t.Fatalf("CastSpell(%s) error = %v", spell, err)
	}
	if w := a.windowOf(t, a.ana, playv1.ReactionKind_REACTION_KIND_COUNTERSPELL); w != nil {
		a.mustAnswer(t, a.ana, e, w.GetId(), passAnswer)
	}
}

// What a held cast ended goes in the cast's own event: the undo of the pass leaves Brisa asleep, the cast's undo gives
// all back.
func TestUndoOfAHeldSleepGivesTheConcentrationBackWithTheCast(t *testing.T) {
	t.Parallel()
	a, e := newBossFight(t)
	a.concentrate(t, "Brisa", huntersMark)
	a.h.roller.queue(8, 8, 8, 8, 8)
	a.bossCasts(t, e, sleepSpell, 1, "Brisa", poolInApp)
	asleep := func(when string, want bool, concentration string) {
		t.Helper()
		got := hasCondition(a.get(t, a.master), t, "Brisa", unconscious)
		if spell := a.concentrationAs(t, a.master, "Brisa"); got != want || spell != concentration {
			t.Fatalf("%s: asleep = %v, concentration %q; want %v and %q", when, got, spell, want, concentration)
		}
	}
	asleep("after the pass", true, "")
	for i, want := range []struct {
		asleep bool
		spell  string
	}{{true, ""}, {false, huntersMark}} {
		if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
			t.Fatalf("undo %d: error = %v", i+1, err)
		}
		asleep("after an undo", want.asleep, want.spell)
	}
}

func TestPowerWordKillEndsTheConcentration(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"Goblin", "Brisa"} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			a, e := newBossFight(t)
			a.concentrate(t, label, huntersMark)
			a.bossCasts(t, e, powerWordKill, 9, label, noCastRoll)
			if got := a.concentrationAs(t, a.master, label); got != "" || concentrationLines(t, a, e) != 1 {
				t.Fatalf("at 0 hit points it concentrates on %q with %d lines, want none and one", got, concentrationLines(t, a, e))
			}
			a.undoUntilConcentrating(t, e, label, huntersMark)
			if got := a.concentrationAs(t, a.master, label); got != huntersMark {
				t.Errorf("after the undo it concentrates on %q, want %q", got, huntersMark)
			}
		})
	}
}

// undoUntilConcentrating undoes the pass and then the cast, stopping once label concentrates on spell again.
func (a *armed) undoUntilConcentrating(t *testing.T, e *playv1.Encounter, label, spell string) {
	t.Helper()
	for range 2 {
		if a.concentrationAs(t, a.master, label) == spell {
			return
		}
		if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
			t.Fatalf("UndoLastAction() error = %v", err)
		}
	}
}

// sleepBoth has Pensantus put Goblin 1 (the one with fewer hit points) and Goblin 2 to sleep.
func sleepBoth(t *testing.T, a *armed, e *playv1.Encounter) {
	t.Helper()
	a.execSQL(t, `UPDATE combatants SET hp_current = 3 WHERE id = $1`, a.id(t, "Goblin 1"))
	a.h.roller.queue(8, 8, 8, 8, 8)
	a.mustCast(t, a.ana, e, "Pensantus", sleepSpell, slotOfLevel(1), a.at(t, "Goblin 1", "Goblin 2"), poolInApp)
	for _, label := range []string{"Goblin 1", "Goblin 2"} {
		if !hasCondition(a.get(t, a.master), t, label, unconscious) {
			t.Fatalf("setup: %s is not asleep", label)
		}
	}
}

// The first creature's lost concentration frees the second one, and putting that one to sleep does not write what was
// freed back. The undo gives both as they were.
func TestSleepOnACasterAndItsPrisoner(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.passTo(t, a.castersFight(t, 2), "Pensantus")
	a.mustAddEffect(t, e, holdPerson, []string{"Goblin 2"}, func(r *playv1.AddLastingEffectRequest) {
		withCaster(t, a, "Goblin 1")(r)
		a.rounds(t, 3, "Goblin 1")(r)
	})
	if got := a.concentrationAs(t, a.master, "Goblin 1"); got != holdPerson || !hasCondition(a.get(t, a.master), t, "Goblin 2", conditionParalyzed) {
		t.Fatalf("setup: Goblin 1 concentrates on %q, want Hold Person on Goblin 2", got)
	}
	sleepBoth(t, a, e)
	if hasCondition(a.get(t, a.master), t, "Goblin 2", conditionParalyzed) {
		t.Error("Goblin 2 is still paralyzed after its captor fell asleep")
	}
	if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	view := a.get(t, a.master)
	got := byLabel(t, view, "Goblin 2").GetConditions()
	if a.concentrationAs(t, a.master, "Goblin 1") != holdPerson || !slices.Equal(got, []string{conditionParalyzed}) {
		t.Errorf("after the undo Goblin 1 concentrates on %q and Goblin 2 has %v, want Hold Person and paralyzed alone", a.concentrationAs(t, a.master, "Goblin 1"), got)
	}
}

func TestSleepOnTwoCastersAndItsUndo(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.passTo(t, a.castersFight(t, 2), "Pensantus")
	a.concentrate(t, "Goblin 1", huntersMark)
	a.concentrate(t, "Goblin 2", webSpell)
	want := map[string]string{"Goblin 1": huntersMark, "Goblin 2": webSpell}
	sleepBoth(t, a, e)
	for label := range want {
		if got := a.concentrationAs(t, a.master, label); got != "" {
			t.Errorf("asleep, %s concentrates on %q, want none", label, got)
		}
	}
	if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	for label, spell := range want {
		if got := a.concentrationAs(t, a.master, label); got != spell || hasCondition(a.get(t, a.master), t, label, unconscious) {
			t.Errorf("after the undo %s concentrates on %q, want %q and awake", label, got, spell)
		}
	}
}

// A table spell that stuns ends, outside a combat, what the characters it lands on concentrate on; the caster's own
// concentration, when it is that spell, stays.
func TestOutsideACombatASpellThatStunsClosesTheCast(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		mark := tableSpell("Marca de Nanquim", 1, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED, tableTarget(rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURE))
		mark.Concentration = true
		mark.Duration = &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_TIMED, Amount: 1, Unit: rulesv1.SpellDurationUnit_SPELL_DURATION_UNIT_MINUTE, UpTo: true}
		mark.Effect = &rulesv1.TableSpellEffect{Conditions: []string{"condition:stunned"}, Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC}
		if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: mark},
		})); err != nil {
			t.Fatalf("CreateTableEntry(Marca de Nanquim) error = %v", err)
		}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			abilities(10, 14, 12, 16, 10), nil, []string{fireBolt}, []string{tableMark}, []string{tableMark})
		a.bri = a.bia.castingHero(t, a.campaignID, "Brisa", classLevel("class:cleric", 3, "subclass:life"),
			abilities(10, 16, 14, 16, 8), []string{sacredFlame}, nil, []string{blessKey}, "")
	})
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren, a.pens})
	a.wantBlessRows(t, "before the stun", 1)
	a.mustCastOut(t, a.ana, a.pens, tableMark, slotOfLevel(1), false, []*charactersv1.Character{a.bri})
	a.wantBlessRows(t, "after Brisa is stunned", 0)
	// On the caster himself, the cast that stuns him is the concentration it must not close.
	own := a.mustCastOut(t, a.ana, a.pens, tableMark, slotOfLevel(1), false, []*charactersv1.Character{a.pens}).GetCast()
	if c := a.castByID(t, a.master, own.GetId()); c.GetStatus() != playv1.OutsideCastStatus_OUTSIDE_CAST_STATUS_ACTIVE {
		t.Errorf("the cast that stuns its own caster = %v, want still active", c)
	}
}
