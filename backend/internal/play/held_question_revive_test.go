package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
)

// Bringing a character back while a combat runs is a change of the combat (RN-03, RN-31): what waited for the character ends,
// whether its combatant was defeated in the combat or only marked dead from its page.

func (a *armed) markDeadAndRevive(t *testing.T, characterID string, mark bool) {
	t.Helper()
	if mark {
		if _, err := a.master.characters.MarkCharacterDead(t.Context(), connect.NewRequest(&charactersv1.MarkCharacterDeadRequest{CampaignId: a.campaignID, CharacterId: characterID})); err != nil {
			t.Fatalf("MarkCharacterDead() error = %v", err)
		}
	}
	if _, err := a.master.characters.ReviveCharacter(t.Context(), connect.NewRequest(&charactersv1.ReviveCharacterRequest{CampaignId: a.campaignID, CharacterId: characterID, IdempotencyKey: newKey()})); err != nil {
		t.Fatalf("ReviveCharacter() error = %v", err)
	}
}

func TestReviveEndsTheDeathSaveQuestionOfACharacterMarkedDeadFromItsPage(t *testing.T) {
	t.Parallel()
	a, e, id := askedDeathSave(t)
	a.markDeadAndRevive(t, a.toren.GetId(), true)
	wantEndedOnce(t, favorPartyOf(t, a), id, false)
	if _, err := a.attack(t, a.caio, e, "Toren", battleaxe, "Goblin", d20(10)); err != nil {
		t.Errorf("Toren's attack on the same turn error = %v, want it accepted", err)
	}
}
