package play

import (
	"strings"
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// An NPC's summoning spell of 1 action is a spell the app only records (#1586): the slot, the action and the
// concentration are spent, no creature is made and the master adds them by hand. A player's character still says
// what it summons. These tests need the database (MEURPG_TEST_DATABASE_URL).

const npcSummoner = "Druida Cinzenta"

// casterNPCFight is the party of newCasters and one hand-made NPC of the class, at level 5, first in the order.
func casterNPCFight(t *testing.T, name, class string, prepared []string) (*armed, *playv1.Encounter) {
	t.Helper()
	a := newCasters(t)
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 8, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 10},
		RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: class, Level: 5}}, PreparedSpellKeys: prepared,
	}}}
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: name, Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter() error = %v", err)
	}
	e := a.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}, {CharacterId: a.goblin.GetId()}},
		npcRolls: []int{20, 1}, reveal: []string{name, "Goblin"},
		at:      map[string][2]int32{name: {3, 5}, "Goblin": {4, 5}, "Pensantus": {8, 5}, "Toren": {3, 4}, "Brisa": {8, 6}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	return a, e
}

func npcDruidFight(t *testing.T) (*armed, *playv1.Encounter) {
	t.Helper()
	return casterNPCFight(t, npcSummoner, "class:druid", []string{conjureAnimals, "spell:barkskin"})
}

// thirdSlotsFree is how many 3rd-level slots the NPC's table says are free.
func (a *armed) thirdSlotsFree(t *testing.T, e *playv1.Encounter, label string) int {
	t.Helper()
	for _, row := range npcCastingIn(t, a.mustOptions(t, a.master, e, label)).Slots {
		if row.Level == 3 {
			return row.Free
		}
	}
	t.Fatalf("%s has no 3rd-level slot row", label)
	return 0
}

// The cast spends the slot and the action, starts the concentration and is in the log; no combatant joins.
func TestAnNPCsSummoningSpellIsRecordedAndMakesNoCreature(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	before := len(a.get(t, a.master).GetCombatants())
	free := a.thirdSlotsFree(t, e, npcSummoner)
	res := a.mustCast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), nil, noCastRoll)

	after := a.get(t, a.master)
	if got := len(after.GetCombatants()); got != before || len(res.GetSummonedCombatantIds()) != 0 {
		t.Errorf("combatants = %d (were %d), summoned = %v, want none made", got, before, res.GetSummonedCombatantIds())
	}
	druid := byLabel(t, after, npcSummoner)
	if !druid.GetActionUsed() || druid.GetConcentrationSpell() != conjureAnimals {
		t.Errorf("action used = %v, concentration = %q, want the action spent on %s", druid.GetActionUsed(), druid.GetConcentrationSpell(), conjureAnimals)
	}
	if got := a.thirdSlotsFree(t, after, npcSummoner); got != free-1 {
		t.Errorf("free 3rd-level slots = %d, want %d", got, free-1)
	}
	if entry := spellEntry(t, a.log(t, a.master, e)); entry.GetKey() != conjureAnimals || entry.GetKeyNamePt() != "Conjurar Animais" || entry.GetSpell().GetSlot().GetLevel() != 3 {
		t.Errorf("log entry = %v, want Conjurar Animais with a 3rd-level slot", entry)
	}
}

// The web's common sheet names a creature, as for the other conjure spells the app records: the cast takes it.
func TestAnNPCsRecordedSummonTakesTheTargetTheCommonSheetNames(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	res := a.mustCast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), a.at(t, npcSummoner), noCastRoll)
	if len(res.GetCast().GetTargets()) != 1 || len(res.GetSummonedCombatantIds()) != 0 {
		t.Errorf("targets = %v, summoned = %v, want one target and no creature", res.GetCast().GetTargets(), res.GetSummonedCombatantIds())
	}
}

// A second concentration spell ends the recorded summon, as it ends any other.
func TestAnNPCsSecondConcentrationEndsTheRecordedSummon(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	a.mustCast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), nil, noCastRoll)
	e = a.passTo(t, a.mustEndTurn(t, a.master, e), npcSummoner)
	res := a.mustCast(t, a.master, e, npcSummoner, "spell:barkskin", slotOfLevel(2), a.at(t, npcSummoner), noCastRoll)
	if got := res.GetCast().GetConcentrationEndedSpellKey(); got != conjureAnimals {
		t.Errorf("concentration ended = %q, want %s", got, conjureAnimals)
	}
}

// The undo gives back the slot, the action and the concentration.
func TestUndoKindSpellCastByAnNPCOfASummoningSpell(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	w := newUndoWatch(t, a)
	delta := append(undoDelta{"+ db/npc_spell_use[.character_id=#,.creature_spent={},.slots_used.3=0]={}"}, deltaNPCThirdSlotZero...)

	w.run(t, "the NPC's Conjurar Animais", delta, func() {
		a.mustCast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), nil, noCastRoll)
	})
}

// An NPC's cast takes no `summon`: nothing is spent.
func TestAnNPCsSummoningSpellRefusesTheCreaturesChosen(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	free := a.thirdSlotsFree(t, e, npcSummoner)
	_, err := a.cast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), nil, func(r *playv1.CastSpellRequest) {
		r.Roll = &playv1.CastSpellRequest_D20Face{D20Face: 11}
		r.Summon = &playv1.SummonChoice{Option: 1, CreatureKeys: []string{direWolf, direWolf}}
	})
	wantCode(t, "CastSpell(an NPC's summon with the creatures)", err, connect.CodeInvalidArgument)
	if got := a.thirdSlotsFree(t, e, npcSummoner); got != free {
		t.Errorf("free 3rd-level slots = %d, want %d", got, free)
	}
}

// A player's character still says what it summons.
func TestAPlayersSummoningSpellStillNeedsTheCreatures(t *testing.T) {
	t.Parallel()
	a := newSummoners(t)
	e := a.toSalvia(t, a.summonersFight(t))
	_, err := a.cast(t, a.bia, e, "Sálvia", conjureAnimals, slotOfLevel(3), nil, noCastRoll)
	wantCode(t, "CastSpell(a player's summon with no creatures)", err, connect.CodeInvalidArgument)
	if got := usedSlots(a.vitals(t, a.bri), 3); got != 0 {
		t.Errorf("3rd-level slots used = %d, want 0", got)
	}
}

// An NPC cleric casts Revivify on an NPC that fell.
func TestAnNPCCastsRevivify(t *testing.T) {
	t.Parallel()
	const cleric = "Clériga Cinzenta"
	a, e := casterNPCFight(t, cleric, "class:cleric", []string{revivify})
	if _, err := a.adjustHP(t, e, "Goblin", damageHP(99)); err != nil {
		t.Fatalf("AdjustCombatantHitPoints() error = %v", err)
	}
	free := a.thirdSlotsFree(t, e, cleric)
	if _, err := a.castRevivify(t, a.master, e, cleric, "Goblin"); err != nil {
		t.Fatalf("CastSpell(Revivify) error = %v", err)
	}
	after := a.get(t, a.master)
	if got := byLabel(t, after, "Goblin").GetHitPointsCurrent(); got != 1 {
		t.Errorf("the Goblin's hit points = %d, want 1", got)
	}
	if got := a.thirdSlotsFree(t, after, cleric); got != free-1 {
		t.Errorf("free 3rd-level slots = %d, want %d", got, free-1)
	}
}

// The Mage's Fire Bolt through CastSpell rolls to hit: a hit opens its damage. Toren stands next to it, so the ranged
// attack has disadvantage and two d20.
func TestAnNPCsAttackCantripThroughCastSpellRollsToHit(t *testing.T) {
	t.Parallel()
	a, e := mageFight(t)
	e = a.passTo(t, e, "Mago")
	res := a.mustCast(t, a.master, e, "Mago", fireBolt, nil, a.at(t, "Toren"), func(r *playv1.CastSpellRequest) {
		r.Roll, r.D20Faces = nil, []int32{19, 18}
	})
	if got := res.GetCast().GetTargets(); len(got) != 1 || got[0].GetOutcome() != playv1.AttackOutcome_ATTACK_OUTCOME_HIT {
		t.Errorf("targets = %v, want a hit", got)
	}
	if got := len(res.GetCast().GetPendingDamages()); got != 1 {
		t.Errorf("pending damages = %d, want 1", got)
	}
}

// A creature the master names in a recorded summon is held to the range (60 ft) and to total cover, as any target is (#1586).
func TestAnNPCsRecordedSummonHoldsANamedTargetToRangeAndCover(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		set  func(t *testing.T, a *armed)
		rule playv1.MasterRule
	}{
		"out of range": {func(t *testing.T, a *armed) { t.Helper(); a.put(t, "Toren", 19, 9) }, ruleSpellRange},
		"total cover": {func(t *testing.T, a *armed) {
			t.Helper()
			a.execSQL(t, `UPDATE combatants SET cover_mark = 'total' WHERE label = 'Toren'`)
		}, ruleTotalCover},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, e := npcDruidFight(t)
			free := a.thirdSlotsFree(t, e, npcSummoner)
			tc.set(t, a)
			_, err := a.cast(t, a.master, e, npcSummoner, conjureAnimals, slotOfLevel(3), a.at(t, "Toren"), noCastRoll)
			wantOnlyRule(t, "a recorded summon at a target "+name, err, tc.rule)
			if got := a.thirdSlotsFree(t, e, npcSummoner); got != free {
				t.Errorf("free 3rd-level slots = %d, want %d", got, free)
			}
		})
	}
}

// Only a spell's summon is recorded: an NPC's table feature summon still says what it summons, and no combatant is made.
func TestAnNPCsTableFeatureSummonIsNotRecorded(t *testing.T) {
	t.Parallel()
	const keeper = "Guardiã Cinzenta"
	f := newFeatureSummoners(t)
	opts := f.featureOptions(t)
	made, err := f.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: f.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: keeper,
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: f.class, Level: 5}},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter() error = %v", err)
	}
	e := f.start(t, plan{
		npcs:     []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}, {CharacterId: f.goblin.GetId()}},
		npcRolls: []int{20, 1}, players: map[string]int32{"Pensantus": 10, "Sálvia": 9, "Toren": 8},
	})
	before := len(f.get(t, f.master).GetCombatants())
	_, err = f.cast(t, f.master, e, keeper, opts.GetSpellKey(), nil, nil, func(r *playv1.CastSpellRequest) { r.GrantedBy = opts.GetGrantedBy() })
	wantCode(t, "CastSpell(an NPC's feature summon with no creatures)", err, connect.CodeInvalidArgument)
	if err != nil && !strings.Contains(err.Error(), "a summoning spell needs it") {
		t.Errorf("error = %v, want the refusal of a summon with no creatures", err)
	}
	if got := len(f.get(t, f.master).GetCombatants()); got != before {
		t.Errorf("combatants = %d, want %d", got, before)
	}
}

// An NPC cannot hold a summoning spell with the Ready action: the recorded summon is a cast on its turn alone.
func TestAnNPCCannotReadyASummoningSpell(t *testing.T) {
	t.Parallel()
	a, e := npcDruidFight(t)
	free := a.thirdSlotsFree(t, e, npcSummoner)
	_, err := a.ready(t, a.master, a.readySpell(t, e, npcSummoner, conjureAnimals, 3, ""))
	wantBlockedBy(t, "ReadyAction(an NPC's Conjurar Animais)", err, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_READY_SPELL_NOT_RELEASABLE)
	if got := a.thirdSlotsFree(t, e, npcSummoner); got != free {
		t.Errorf("free 3rd-level slots = %d, want %d", got, free)
	}
}
