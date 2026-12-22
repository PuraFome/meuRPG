package play

import (
	"testing"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// A character marked dead from its page while its combatant fights on is revived by Revivify from outside the combat (RN-03).
func TestRevivifyOfACharacterMarkedDeadFromItsPageWhileItsCombatantStands(t *testing.T) {
	t.Parallel()
	a, e := newMortuary(t)
	if _, err := a.master.combat.RemoveCombatant(t.Context(), connect.NewRequest(&playv1.RemoveCombatantRequest{
		CampaignId: a.campaignID, EncounterId: e.GetId(), CombatantId: a.id(t, "Ilaria"), IdempotencyKey: newKey(),
	})); err != nil {
		t.Fatalf("RemoveCombatant() error = %v", err)
	}
	if _, err := a.master.characters.MarkCharacterDead(t.Context(), connect.NewRequest(&charactersv1.MarkCharacterDeadRequest{CampaignId: a.campaignID, CharacterId: a.toren.GetId()})); err != nil {
		t.Fatalf("MarkCharacterDead() error = %v", err)
	}
	req, err := a.ask(a.ana, a.pens, a.toren, newKey())
	if err != nil {
		t.Fatalf("RequestRevivify() error = %v", err)
	}
	done, err := a.answerRevivify(t, a.master, req.GetId(), true, newKey())
	if err != nil || done.GetStatus() != playv1.RevivifyRequestStatus_REVIVIFY_REQUEST_STATUS_CONFIRMED {
		t.Fatalf("ConfirmRevivifyTime(true) = %v, %v; want confirmed", done, err)
	}
	for _, r := range a.requests(t, a.master) {
		if r.GetStatus() == playv1.RevivifyRequestStatus_REVIVIFY_REQUEST_STATUS_PENDING {
			t.Errorf("a request is still pending: %v", r)
		}
	}
}
