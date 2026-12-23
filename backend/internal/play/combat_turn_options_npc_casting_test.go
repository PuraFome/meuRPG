package play

import (
	"encoding/json"
	"reflect"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/encoding/protojson"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// The master's card casts any spell of an NPC (#1586): GetTurnOptions carries the NPC's slot table, a level with
// no slot free included, and its spell attack bonus. These tests need the database (MEURPG_TEST_DATABASE_URL).

// slotRow is a row of the NPC's slot table, as the screen reads it from the JSON of the answer.
type slotRow struct {
	Level int  `json:"level"`
	Pact  bool `json:"pact"`
	Free  int  `json:"free"`
	Total int  `json:"total"`
}

// npcCastingOf is what the answer says of an NPC's casting.
type npcCastingOf struct {
	Slots       []slotRow `json:"npcSpellSlots"`
	AttackBonus *int      `json:"npcSpellAttackBonus"`
}

func npcCastingIn(t *testing.T, res *playv1.GetTurnOptionsResponse) npcCastingOf {
	t.Helper()
	body, err := protojson.Marshal(res)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var out npcCastingOf
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	return out
}

// mageSlotRows is the Mage's slot table with that many 1st-level slots free.
func mageSlotRows(firstFree int) []slotRow {
	return []slotRow{
		{Level: 1, Free: firstFree, Total: 4},
		{Level: 2, Free: 3, Total: 3},
		{Level: 3, Free: 3, Total: 3},
		{Level: 4, Free: 3, Total: 3},
		{Level: 5, Free: 1, Total: 1},
	}
}

// The master reads the Mage's table and its stat block's +6 to hit, before and after a 1st-level cast.
func TestTheMasterReadsAnNPCsSlotTableAndAttackBonus(t *testing.T) {
	t.Parallel()
	a, e := mageFight(t)
	e = a.passTo(t, e, "Mago")
	before := npcCastingIn(t, a.mustOptions(t, a.master, e, "Mago"))
	if !reflect.DeepEqual(before.Slots, mageSlotRows(4)) {
		t.Errorf("the slot table = %+v, want %+v", before.Slots, mageSlotRows(4))
	}
	if before.AttackBonus == nil || *before.AttackBonus != 6 {
		t.Errorf("the spell attack bonus = %v, want 6", before.AttackBonus)
	}
	a.mustCast(t, a.master, e, "Mago", magicMissileSpell, slotOfLevel(1), []*playv1.SpellTarget{darts(a, t, "Toren", 3)}, noCastRoll)
	after := npcCastingIn(t, a.mustOptions(t, a.master, a.get(t, a.master), "Mago"))
	if !reflect.DeepEqual(after.Slots, mageSlotRows(3)) {
		t.Errorf("the slot table after the cast = %+v, want %+v", after.Slots, mageSlotRows(3))
	}
}

// A level with no slot free is listed, though no spell offers it any more: the Mage's only 5th-level slot.
func TestTheSlotTableListsALevelWithNoneFree(t *testing.T) {
	t.Parallel()
	a, e := mageFight(t)
	e = a.passTo(t, e, "Mago")
	a.mustCast(t, a.master, e, "Mago", magicMissileSpell, slotOfLevel(5), []*playv1.SpellTarget{darts(a, t, "Toren", 7)}, noCastRoll)
	res := a.mustOptions(t, a.master, a.get(t, a.master), "Mago")
	got := npcCastingIn(t, res).Slots
	want := slotRow{Level: 5, Free: 0, Total: 1}
	if len(got) != 5 || got[4] != want {
		t.Errorf("the slot table = %+v, want five levels ending in %+v", got, want)
	}
	if _, _, ok := freeSlotsOf(res, magicMissileSpell, 5); ok {
		t.Error("the spell still offers the spent 5th-level slot")
	}
}

// A hand-made NPC warlock reads its pact slots as a pact row, one fewer after a cast with one.
func TestTheSlotTableOfAnNPCWarlockIsItsPactSlots(t *testing.T) {
	t.Parallel()
	a := newCasters(t)
	sheet := &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
		BaseScores: &rulesv1.AbilityScores{Strength: 8, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 10, Charisma: 16},
		RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{{ClassKey: "class:warlock", Level: 3}},
		CantripKeys: []string{"spell:eldritch-blast"}, KnownSpellKeys: []string{"spell:invisibility"}, PreparedSpellKeys: []string{"spell:invisibility"},
	}}}
	made, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: "Bruxo Cinzento", Sheet: sheet,
	}))
	if err != nil {
		t.Fatalf("CreateCharacter() error = %v", err)
	}
	e := a.start(t, plan{
		npcs: []*playv1.Participant{{CharacterId: made.Msg.GetCharacter().GetId()}}, npcRolls: []int{20}, reveal: []string{"Bruxo Cinzento"},
		at:      map[string][2]int32{"Bruxo Cinzento": {2, 5}, "Pensantus": {5, 5}, "Toren": {6, 5}, "Brisa": {5, 6}},
		players: map[string]int32{"Pensantus": 10, "Toren": 9, "Brisa": 8},
	})
	row := func(free int) []slotRow { return []slotRow{{Level: 2, Pact: true, Free: free, Total: 2}} }
	if got := npcCastingIn(t, a.mustOptions(t, a.master, e, "Bruxo Cinzento")); !reflect.DeepEqual(got.Slots, row(2)) || got.AttackBonus == nil || *got.AttackBonus != 5 {
		t.Fatalf("the warlock's casting = %+v (bonus %v), want %+v and +5", got.Slots, got.AttackBonus, row(2))
	}
	a.mustCast(t, a.master, e, "Bruxo Cinzento", "spell:invisibility", &playv1.SpellSlot{Level: 2, Pact: true}, a.at(t, "Bruxo Cinzento"), noCastRoll)
	if got := npcCastingIn(t, a.mustOptions(t, a.master, a.get(t, a.master), "Bruxo Cinzento")).Slots; !reflect.DeepEqual(got, row(1)) {
		t.Errorf("the slot table after the cast = %+v, want %+v", got, row(1))
	}
}

// A creature with no spell has neither number; one that only casts innately has no slot row and has a bonus.
func TestAnNPCWithNoSlotsHasNoSlotTable(t *testing.T) {
	t.Parallel()
	t.Run("casts nothing", func(t *testing.T) {
		t.Parallel()
		a, e := mageFight(t)
		if got := npcCastingIn(t, a.mustOptions(t, a.master, e, "Goblin")); got.Slots != nil || got.AttackBonus != nil {
			t.Errorf("the Goblin's casting = %+v, want none", got)
		}
	})
	t.Run("innate only", func(t *testing.T) {
		t.Parallel()
		a, e := monsterFight(t, "monster:couatl", "Couatl")
		if got := npcCastingIn(t, a.mustOptions(t, a.master, e, "Couatl")); got.Slots != nil || got.AttackBonus == nil {
			t.Errorf("the Couatl's casting = %+v, want a bonus and no slots", got)
		}
	})
}

// The master reads neither number on a player's character or on its creature.
func TestAPlayersCharacterAndCreatureCarryNoNPCCasting(t *testing.T) {
	t.Parallel()
	t.Run("a wizard", func(t *testing.T) {
		t.Parallel()
		a, e := mageFight(t)
		if got := npcCastingIn(t, a.mustOptions(t, a.master, e, "Pensantus")); got.Slots != nil || got.AttackBonus != nil {
			t.Errorf("Pensantus's options carry %+v, want none", got)
		}
	})
	t.Run("a familiar", func(t *testing.T) {
		t.Parallel()
		a, e := familiarFight(t, true)
		for _, u := range []*user{a.master, a.ana} {
			if got := npcCastingIn(t, a.mustOptions(t, u, e, "Nanquim")); got.Slots != nil || got.AttackBonus != nil {
				t.Errorf("the familiar's options carry %+v, want none", got)
			}
		}
	})
}

// deltaNPCThirdSlotZero is deltaNPCSlotsZero for a 3rd-level slot: the level stays in the count with no use.
var deltaNPCThirdSlotZero = undoDelta{"+ db/combatants[#].slots_used.3=0", "- db/combatants[#].slots_used={}"}

// The undo of an NPC's cast with a slot and concentration (the Mage flies) gives the slot back and ends the spell.
func TestUndoKindSpellCastByAnNPCWithConcentration(t *testing.T) {
	t.Parallel()
	a, e := mageFight(t)
	e = a.passTo(t, e, "Mago")
	w := newUndoWatch(t, a)

	w.run(t, "the Mage's Voo", deltaNPCThirdSlotZero, func() {
		a.mustCast(t, a.master, e, "Mago", "spell:fly", slotOfLevel(3), a.at(t, "Mago"), noCastRoll)
		if got := byLabel(t, a.get(t, a.master), "Mago").GetConcentrationSpell(); got != "spell:fly" {
			t.Fatalf("the Mage concentrates on %q, want Fly", got)
		}
	})
}
