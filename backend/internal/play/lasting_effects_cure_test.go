package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A cure ends every source of the condition it cures, an effect that gives it too, and its undo brings each back.
// These tests need the database (MEURPG_TEST_DATABASE_URL).

const curedPoison = "condition:poisoned"

// curedLines counts the master's lines of an effect a cure ended.
func (a *armed) curedLines(t *testing.T, e *playv1.Encounter) int {
	t.Helper()
	n := 0
	for _, r := range a.log(t, a.master, e).GetRounds() {
		for _, en := range r.GetEntries() {
			if en.GetEffect().GetReason() == endCured {
				n++
			}
		}
	}
	return n
}

// wantCured checks that the combatant has not the condition, by itself or of an effect.
func (a *armed) wantCured(t *testing.T, e *playv1.Encounter, when, label, key string) {
	t.Helper()
	a.wantHas(t, when, label, key, false)
	a.wantOwn(t, e, when, label)
	if n := len(a.rowsOf(t, `SELECT id::text FROM combatant_states WHERE combatant_id = $1 AND $2 = ANY(condition_keys)`, a.id(t, label), key)); n != 0 {
		t.Errorf("%s: %d effects still give %s", when, n, key)
	}
}

func (a *armed) curePoisonOfNael(t *testing.T, e *playv1.Encounter) func() {
	t.Helper()
	return func() {
		if _, err := a.layOnHands(t, a.caio, e, "Tavo", "Nael", cureOf(playv1.LayOnHandsCure_LAY_ON_HANDS_CURE_POISON)); err != nil {
			t.Fatalf("UseLayOnHands() error = %v", err)
		}
	}
}

// The poison of a lasting effect does not come back with the next turn.
func TestLayOnHandsEndsTheEffectThatPoisons(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	e := a.resourceFight(t)
	a.giveByEffect(t, e, curedPoison, "Nael")
	cure := a.curePoisonOfNael(t, e)
	newUndoWatch(t, a).run(t, "a cure of a lasting poison", nil, cure)
	cure()
	a.wantCured(t, e, "after the cure", "Nael", curedPoison)
	if n := a.curedLines(t, e); n != 1 {
		t.Errorf("lines of an effect a cure ended = %d, want 1", n)
	}
	a.passTo(t, e, "Nael")
	a.wantCured(t, e, "on its next turn", "Nael", curedPoison)
}

// A mark of the master and an effect are two sources: the cure ends both.
func TestACureEndsTheMarkAndTheEffect(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	e := a.resourceFight(t)
	a.setConditions(t, e, "Nael", curedPoison)
	a.giveByEffect(t, e, curedPoison, "Nael")
	a.wantOwn(t, e, "with both sources", "Nael", curedPoison)
	cure := a.curePoisonOfNael(t, e)
	newUndoWatch(t, a).run(t, "a cure of a poison with two sources", nil, cure)
	cure()
	a.wantCured(t, e, "after the cure", "Nael", curedPoison)
}

// The effect was all its caster's concentration held: the concentration falls, and the undo gives it back.
func TestACureOfTheLastTargetEndsTheConcentration(t *testing.T) {
	t.Parallel()
	a := newResourceTable(t)
	e := a.resourceFight(t)
	effect := a.giveByEffect(t, e, curedPoison, "Nael")
	const spell = "spell:hold-person"
	goblin := a.id(t, "Goblin")
	a.execSQL(t, `UPDATE combatant_states SET concentration = true, source_id = $2, source_key = $3 WHERE id = $1`, effect, goblin, spell)
	a.execSQL(t, `UPDATE combatants SET concentration_spell = $2 WHERE id = $1`, goblin, spell)
	held := func() int {
		return len(a.rowsOf(t, `SELECT id::text FROM combatants WHERE id = $1 AND concentration_spell IS NOT NULL`, goblin))
	}
	cure := a.curePoisonOfNael(t, e)
	newUndoWatch(t, a).run(t, "a cure of the last target of a concentration", nil, cure)
	if held() != 1 {
		t.Fatal("after the undo the goblin does not concentrate")
	}
	cure()
	if held() != 0 {
		t.Error("the goblin still concentrates on a spell that holds nobody")
	}
}

// Heal ends the effects that blind and deafen.
func TestHealEndsTheEffectsThatBlindAndDeafen(t *testing.T) {
	t.Parallel()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	a.correct(t, a.toren, hpIs(10))
	a.giveByEffect(t, e, blindedC, "Toren")
	a.giveByEffect(t, e, deafenedC, "Toren")
	a.passTo(t, e, "Brisa")
	heal := func() { a.mustCast(t, a.bia, e, "Brisa", healSpell, slotOfLevel(6), a.at(t, "Toren"), noCastRoll) }
	newUndoWatch(t, a).run(t, "Cura Completa", nil, heal)
	heal()
	a.wantCured(t, e, "after Heal", "Toren", blindedC)
	a.wantCured(t, e, "after Heal", "Toren", deafenedC)
	a.passTo(t, e, "Toren")
	a.wantCured(t, e, "on his next turn", "Toren", blindedC)
}

// Heal cast out of a combat ends them on the character too.
func TestHealOutsideCombatEndsTheEffectThatBlinds(t *testing.T) {
	t.Parallel()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	a.giveByEffect(t, e, blindedC, "Toren")
	a.endCombat(t, e)
	held := func() int {
		return len(a.rowsOf(t, `SELECT id::text FROM character_effects WHERE character_id = $1`, a.toren.GetId()))
	}
	if held() != 1 {
		t.Fatalf("effects on Toren after the combat = %d, want 1", held())
	}
	a.mustCastOut(t, a.bia, a.bri, healSpell, slotOfLevel(6), false, []*charactersv1.Character{a.toren})
	if held() != 0 {
		t.Error("the effect that blinds is still on Toren after Heal")
	}
}

// Heal cast by someone out of the combat ends the effects and the master's marks on a character that fights in it.
func TestHealFromOutsideTheFightCuresWhoFightsInIt(t *testing.T) {
	t.Parallel()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	a.giveByEffect(t, e, blindedC, "Toren")
	a.setConditions(t, e, "Toren", blindedC, deafenedC)
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Brisa"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant(Brisa) error = %v", err)
	}
	a.mustCastOut(t, a.bia, a.bri, healSpell, slotOfLevel(6), false, []*charactersv1.Character{a.toren})
	a.wantCured(t, e, "after Heal from outside", "Toren", blindedC)
	a.wantCured(t, e, "after Heal from outside", "Toren", deafenedC)
}

// Heal ends the effect that blinds an NPC with a sheet out of a combat; its healing stays narrated.
func TestHealOutsideCombatCuresAnNPCWithASheet(t *testing.T) {
	t.Parallel()
	a := newHPCasters(t)
	e := a.castersFight(t, 1)
	a.giveByEffect(t, e, blindedC, "Capitão Goblin")
	a.endCombat(t, e)
	held := func() int {
		return len(a.rowsOf(t, `SELECT id::text FROM character_effects WHERE character_id = $1`, a.capitao.GetId()))
	}
	if held() != 1 {
		t.Fatalf("effects on the captain after the combat = %d, want 1", held())
	}
	a.mustCastOut(t, a.master, a.bri, healSpell, slotOfLevel(6), false, []*charactersv1.Character{a.capitao})
	if held() != 0 {
		t.Error("the effect that blinds is still on the captain after Heal")
	}
}

// Out of a combat, the concentration spell whose last effect Heal ends is closed.
func TestHealOutsideCombatClosesTheConcentrationThatHeldOnlyWhatItEnds(t *testing.T) {
	t.Parallel()
	a := newArmedWith(t, func(a *armed) {
		a.toren = a.caio.hero(t, a.campaignID, "Toren", "class:fighter", "race:human", 5, abilities(16, 13, 14, 10, 8), []string{battleaxe}, nil)
		a.pens = a.ana.hero(t, a.campaignID, "Pensantus", "class:wizard", "race:gnome", 3, abilities(10, 14, 12, 16, 8), nil, []string{fireBolt})
		a.bri = a.bia.caster(t, a.campaignID, "Brisa", "class:cleric", "race:human", 11, abilities(10, 16, 14, 16, 8),
			[]string{maceKey}, []string{spareDying}, nil, []string{blessKey, healSpell})
	})
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren})
	a.execSQL(t, `UPDATE character_effects SET condition_keys = ARRAY[$2::text] WHERE character_id = $1`, a.toren.GetId(), blindedC)
	open := func() int {
		return len(a.rowsOf(t, `SELECT id::text FROM spell_casts WHERE spell_key = $1 AND status = $2`, blessKey, castActive))
	}
	if open() != 1 {
		t.Fatalf("active casts of Bless = %d, want 1", open())
	}
	a.mustCastOut(t, a.bia, a.bri, healSpell, slotOfLevel(6), false, []*charactersv1.Character{a.toren})
	if n := a.effectRows(t, a.toren.GetId(), blessKey); n != 0 || open() != 0 {
		t.Errorf("after Heal Toren has %d effects of Bless and %d casts of it are active, want none", n, open())
	}
}

// Hideous Laughter (SRD 5.1) keeps its target prone: nobody stands it up while the spell lasts.
func TestNobodyStandsUpWhileAnEffectGivesProne(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.closeFight(t)
	e = a.passTo(t, e, "Toren")
	a.setConditions(t, e, "Toren", proneCondition) // a source of its own, which outlives the spell
	effect := a.mustAddEffect(t, e, "spell:hideous-laughter", []string{"Toren"}, a.rounds(t, 10, "Pensantus")).GetEffects()[0].GetId()
	if got := byLabel(t, a.get(t, a.master), "Toren").GetStandUpCostDft(); got != 0 {
		t.Errorf("stand_up_cost_dft = %d, want 0", got)
	}
	w := newUndoWatch(t, a)
	for who, u := range map[string]*user{"the player": a.caio, "the master": a.master} {
		w.wantNothingSpent(t, who+"'s stand up", func() error {
			_, err := a.standUp(t, u, e, "Toren")
			return err
		}, func(err error) { wantEncounterBlocked(t, err, blockedCantStandUp) })
	}
	a.endByID(t, e, effect)
	if _, err := a.standUp(t, a.caio, e, "Toren"); err != nil {
		t.Fatalf("StandUp() after the spell error = %v", err)
	}
}

// The master taking Prone off his list still ends the effect that gives it.
func TestTheMastersUntickOfProneEndsItsEffect(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	e := a.castersFight(t, 1)
	a.giveByEffect(t, e, proneCondition, "Goblin")
	a.setConditions(t, e, "Goblin")
	a.wantCured(t, e, "after the list", "Goblin", proneCondition)
}
