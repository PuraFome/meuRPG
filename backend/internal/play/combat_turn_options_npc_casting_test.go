package play

import (
	"encoding/json"
	"reflect"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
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
		{Level: 1, Free: firstFree, Total: 4}, {Level: 2, Free: 3, Total: 3}, {Level: 3, Free: 3, Total: 3},
		{Level: 4, Free: 3, Total: 3}, {Level: 5, Free: 1, Total: 1},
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
