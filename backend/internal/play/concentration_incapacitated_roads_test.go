package play

import (
	"slices"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The roads to being incapacitated that go through another action: a held cast, a spell on several creatures, a spell
// that drops to 0 hit points, a condition that sends creatures away and a table spell outside a combat. These tests need the database.

const powerWordKill = "spell:power-word-kill"

// newBossFight is a combat where an enemy wizard of level 17 (first) and a goblin fight a party in which nobody has
// Counterspell, so no cast of the wizard is held. Brisa and the goblin stand near the wizard.
func newBossFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			abilities(10, 14, 12, 16, 10), nil, []string{fireBolt}, nil, nil)
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			abilities(10, 16, 14, 10, 16), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	spells := []string{powerWordKill}
	id := a.master.bossCaster(t, a.campaignID, "Mago Sombrio", 17, []string{fireBolt}, spells, spells)
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: id}, {CharacterId: a.goblin.GetId()}}, npcRolls: []int{20, 1},
		reveal:  []string{"Mago Sombrio", "Goblin"},
		at:      map[string][2]int32{"Mago Sombrio": {2, 5}, "Goblin": {3, 3}, "Pensantus": {5, 5}, "Toren": {9, 9}, "Brisa": {5, 8}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	return a, e
}

const tableSnare = "spell:laco-de-nanquim@mesa"

// newSnareFight is a combat where Pensantus (on turn) has a table spell that stuns up to two creatures that fail a
// Wisdom save, against a goblin and Draco, an adult red dragon with Legendary Resistance.
func newSnareFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newArmedWith(t, func(a *armed) {
		snare := tableSpell("Laço de Nanquim", 1, "class:wizard", rulesv1.SpellRangeKind_SPELL_RANGE_KIND_RANGED,
			&rulesv1.TableSpellTarget{Kind: rulesv1.TableSpellTargetKind_TABLE_SPELL_TARGET_KIND_CREATURES, Count: 2})
		snare.Duration = &rulesv1.TableSpellDuration{Kind: rulesv1.SpellDurationKind_SPELL_DURATION_KIND_TIMED, Amount: 1, Unit: rulesv1.SpellDurationUnit_SPELL_DURATION_UNIT_MINUTE}
		snare.Save = &rulesv1.SpellSave{Ability: rulesv1.Ability_ABILITY_WISDOM, OnSuccess: rulesv1.SpellSaveSuccess_SPELL_SAVE_SUCCESS_NONE}
		snare.Effect = &rulesv1.TableSpellEffect{
			Applies: rulesv1.TableEffectApplies_TABLE_EFFECT_APPLIES_FAILED_SAVE, Conditions: []string{"condition:stunned"},
			Visibility: rulesv1.TableEffectAudience_TABLE_EFFECT_AUDIENCE_PUBLIC,
		}
		if _, err := a.master.table.CreateTableEntry(t.Context(), connect.NewRequest(&rulesv1.CreateTableEntryRequest{
			CampaignId: a.campaignID, Body: &rulesv1.CreateTableEntryRequest_TableSpell{TableSpell: snare},
		})); err != nil {
			t.Fatalf("CreateTableEntry(Laço de Nanquim) error = %v", err)
		}
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.caster(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 5,
			abilities(10, 14, 12, 16, 10), nil, []string{fireBolt}, []string{tableSnare}, []string{tableSnare})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 3,
			abilities(10, 16, 14, 10, 16), []string{maceKey}, []string{sacredFlame}, nil, []string{cureWounds})
	})
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: a.goblin.GetId()}}, npcRolls: []int{1},
		players: map[string]int32{"Pensantus": 20, "Toren": 15, "Brisa": 10},
		reveal:  []string{"Goblin"}, setup: true,
		at: map[string][2]int32{"Pensantus": {5, 5}, "Toren": {6, 1}, "Brisa": {4, 1}, "Goblin": {2, 5}},
	})
	a.h.roller.queue(1)
	a.mustAddMonsters(t, e, func(r *playv1.AddMonstersRequest) {
		r.CreatureKey, r.Count, r.Name, r.Hidden = adultRedDragon, 1, "Draco", new(false)
	})
	a.begin(t, a.get(t, a.master))
	a.put(t, "Draco", 8, 5)
	e = a.get(t, a.master)
	return a, e
}

// A cast held for Legendary Resistance is replayed by the master's answer. What the replay ended goes in the cast's
// event, not in the answer's, so the cast's undo (the answer never closes the chain) gives all back.
func TestUndoOfAResistedCastGivesTheConcentrationBack(t *testing.T) {
	t.Parallel()
	a, e := newSnareFight(t)
	a.mustAddEffect(t, e, holdPerson, []string{"Toren"}, func(r *playv1.AddLastingEffectRequest) {
		withCaster(t, a, "Goblin")(r)
		a.rounds(t, 3, "Goblin")(r)
	})
	check := func(when string, stunned, paralyzed bool, concentration string) {
		t.Helper()
		view := a.get(t, a.master)
		got := a.concentrationAs(t, a.master, "Goblin")
		if s, p := hasCondition(view, t, "Goblin", "condition:stunned"), hasCondition(view, t, "Toren", conditionParalyzed); s != stunned || p != paralyzed || got != concentration {
			t.Fatalf("%s: Goblin stunned = %v, Toren paralyzed = %v, concentration %q; want %v, %v and %q", when, s, p, got, stunned, paralyzed, concentration)
		}
	}
	check("setup", false, true, holdPerson)
	a.h.roller.queue(1, 1)
	a.mustCast(t, a.ana, e, "Pensantus", tableSnare, slotOfLevel(1), a.at(t, "Draco", "Goblin"), noCastRoll)
	w := a.windowOf(t, a.master, resistKind)
	if w == nil {
		t.Fatalf("the master's windows = %v, want the Legendary Resistance window", a.windows(t, a.master))
	}
	if _, err := a.resistUse(t, a.master, e, w, "Draco"); err != nil {
		t.Fatalf("AnswerReaction() error = %v", err)
	}
	check("after the answer", true, false, "")
	rows, err := a.h.pool.Query(t.Context(), `SELECT kind FROM session_events WHERE payload ? 'ended_concentrations'`)
	if err != nil {
		t.Fatalf("read the events: %v", err)
	}
	kinds, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || !slices.Equal(kinds, []string{eventSpellCast}) {
		t.Errorf("the events with ended concentrations = %v (error %v), want the cast's alone", kinds, err)
	}
	if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
		t.Fatalf("UndoLastAction() error = %v", err)
	}
	check("after the undo", false, true, holdPerson)
	if got := a.resistSpentBy(t, "Draco"); got != 0 {
		t.Errorf("after the undo the dragon spent %d uses, want none", got)
	}
}

func TestPowerWordKillEndsTheConcentration(t *testing.T) {
	t.Parallel()
	for _, label := range []string{"Goblin", "Brisa"} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			a, e := newBossFight(t)
			a.concentrate(t, label, huntersMark)
			a.mustCast(t, a.master, e, "Mago Sombrio", powerWordKill, slotOfLevel(9), a.at(t, label), noCastRoll)
			if got := a.concentrationAs(t, a.master, label); got != "" || concentrationLines(t, a, e) != 1 {
				t.Fatalf("at 0 hit points it concentrates on %q with %d lines, want none and one", got, concentrationLines(t, a, e))
			}
			if err := a.undo(t, a.master, e, lastUndoable(t, a)); err != nil {
				t.Fatalf("UndoLastAction() error = %v", err)
			}
			if got := a.concentrationAs(t, a.master, label); got != huntersMark {
				t.Errorf("after the undo it concentrates on %q, want %q", got, huntersMark)
			}
		})
	}
}

// The master's condition that sends a druid's wolves away tells the druid's player that her creatures changed, and no
// other player.
func TestAConditionThatDismissesCreaturesTellsTheirOwner(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	if _, err := a.summonWolves(t, a.bia, e, 11); err != nil {
		t.Fatalf("CastSpell() error = %v", err)
	}
	g := a.summonersHints(t)
	heard := g.first(func() error {
		_, err := a.conditions(t, a.master, e, "Sálvia", []string{"condition:stunned"}, true, false)
		return err
	}, true)
	if got := a.mustCreatures(t, a.bia, a.bri); len(got) != 0 {
		t.Fatalf("the stunned druid still has %d creatures, want none", len(got))
	}
	if !slices.Contains(heard["Bia"], kCreaturesChanged) {
		t.Errorf("the owner heard %v, want %s", heard["Bia"], kCreaturesChanged)
	}
	for _, other := range []string{"Ana", "Caio"} {
		if slices.Contains(heard[other], kCreaturesChanged) {
			t.Errorf("%s heard %v, want nothing of another's creatures", other, heard[other])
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
