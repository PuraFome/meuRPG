package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
)

// A concentration a character carries into a running fight (RN-19, RN-22). These tests need the database.

// The carried cast loses the rounds its caster fought, not those the fight ran before it came in.
func TestLateJoinACarriedSpellLosesTheRoundsFoughtSinceItCameIn(t *testing.T) {
	t.Parallel()
	a := newCastingParty(t)
	a.mustCastOut(t, a.bia, a.bri, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren})
	e := a.lateParty(t)
	a.setRound(t, e, 5)
	a.mustJoinLate(t, e, a.bri)
	if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM combatant_states WHERE source_key = $1`, blessKey); err != nil {
		t.Fatalf("drop the effects: %v", err)
	}
	a.setRound(t, e, 8)
	a.endCombat(t, e)
	if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != 42 {
		t.Errorf("Bless has %d seconds left, want 42: three rounds since Brisa came in", got)
	}
}

// blessedNPC is a party whose NPC cleric cast Bless on Toren outside combat.
func blessedNPC(t *testing.T) (*armed, *charactersv1.Character) {
	t.Helper()
	a := newCastingParty(t)
	res, err := a.master.characters.CreateCharacter(t.Context(), connect.NewRequest(&charactersv1.CreateCharacterRequest{
		CampaignId: a.campaignID, Kind: charactersv1.CharacterKind_CHARACTER_KIND_BOSS, Name: "Acolyte",
		Sheet: &charactersv1.CharacterSheet{Content: &charactersv1.CharacterSheet_Full{Full: &charactersv1.FullSheet{
			BaseScores: &rulesv1.AbilityScores{Strength: 10, Dexterity: 12, Constitution: 12, Intelligence: 10, Wisdom: 16, Charisma: 8},
			RaceKey:    "race:human", Classes: []*charactersv1.ClassLevel{classLevel("class:cleric", 3, "subclass:life")},
			PreparedSpellKeys: []string{blessKey},
		}}},
	}))
	if err != nil {
		t.Fatalf("CreateCharacter(Acolyte) error = %v", err)
	}
	npc := res.Msg.GetCharacter()
	a.mustCastOut(t, a.master, npc, blessKey, slotOfLevel(1), false, []*charactersv1.Character{a.toren})
	return a, npc
}

func (a *armed) dropBlessEffects(t *testing.T) {
	t.Helper()
	if _, err := a.h.pool.Exec(t.Context(), `DELETE FROM combatant_states WHERE source_key = $1`, blessKey); err != nil {
		t.Fatalf("drop the effects: %v", err)
	}
}

func (a *armed) wantBlessSeconds(t *testing.T, want int32, why string) {
	t.Helper()
	if got := a.oneActive(t, a.master, blessKey).GetDurationSeconds(); got != want {
		t.Errorf("Bless has %d seconds left, want %d: %s", got, want, why)
	}
}

// An NPC that comes into a running fight counts the rounds from then on too.
func TestLateJoinANPCsCarriedSpellLosesTheRoundsFoughtSinceItCameIn(t *testing.T) {
	t.Parallel()
	a, npc := blessedNPC(t)
	e := a.lateParty(t)
	a.setRound(t, e, 5)
	a.mustJoinLate(t, e, npc)
	a.dropBlessEffects(t)
	a.setRound(t, e, 8)
	a.endCombat(t, e)
	a.wantBlessSeconds(t, 42, "three rounds since the NPC came in")
}

// The rounds the fight ran before the NPC came in do not end its cast.
func TestLateJoinANPCsCarriedSpellIsNotEndedByEarlierRounds(t *testing.T) {
	t.Parallel()
	a, npc := blessedNPC(t)
	e := a.lateParty(t)
	a.setRound(t, e, 11)
	a.mustJoinLate(t, e, npc)
	a.dropBlessEffects(t)
	a.endCombat(t, e)
	a.wantBlessSeconds(t, 60, "no round since the NPC came in")
}

// After the undo of an addition, the rounds are counted from the second one.
func TestLateJoinANPCAddedAgainCountsFromTheSecondAddition(t *testing.T) {
	t.Parallel()
	a, npc := blessedNPC(t)
	e := a.lateParty(t)
	a.setRound(t, e, 5)
	a.undoLast(t, a.mustJoinLate(t, e, npc, a.bri))
	a.setRound(t, e, 8)
	a.mustJoinLate(t, e, npc)
	a.dropBlessEffects(t)
	a.setRound(t, e, 10)
	a.endCombat(t, e)
	a.wantBlessSeconds(t, 48, "two rounds since the NPC came in again")
}

// Coming into the fight at 0 hit points is no drop: the character is prone and no line says it fell.
func TestLateJoinACharacterAt0IsProneWithNoLineOfAFall(t *testing.T) {
	t.Parallel()
	a := newArmed(t)
	a.hurt(t, a.bri, 0)
	e := a.lateParty(t)
	a.mustJoinLate(t, e, a.bri)
	a.wantProne(t, "Brisa", true)
	a.wantFell(t, e)
}
