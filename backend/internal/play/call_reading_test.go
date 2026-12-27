package play

import (
	"testing"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
)

// badIDs are the character and the key one request sends.
type badIDs struct{ character, key string }

// The order of the refusals of a call that reads a character and a key: the role's first, the character's, then the key's.
func wantReadingOrder(t *testing.T, role reactRefusal, asMember, asRefused func(badIDs) error) {
	t.Helper()
	good := badIDs{character: newKey(), key: newKey()}
	for name, c := range map[string]struct {
		ids  badIDs
		code connect.Code
		msg  string
	}{
		"a bad character":               {badIDs{"no", good.key}, connect.CodeNotFound, "character not found"},
		"a bad key":                     {badIDs{good.character, "no"}, connect.CodeInvalidArgument, "idempotency_key must be a UUID"},
		"both bad":                      {badIDs{"no", "no"}, connect.CodeNotFound, "character not found"},
		"an empty key":                  {badIDs{good.character, ""}, connect.CodeInvalidArgument, "idempotency_key must be a UUID"},
		"a bad character, an empty key": {badIDs{"no", ""}, connect.CodeNotFound, "character not found"},
		"a character in round brackets": {badIDs{"(" + good.character + ")", "no"}, connect.CodeNotFound, "character not found"},
	} {
		wantPlainRefusal(t, name, asMember(c.ids), c.code, c.msg)
		wantPlainRefusal(t, name+" by one with no role for it", asRefused(c.ids), role.code, role.msg)
	}
}

func TestTheOrderOfTheRefusalsOfAdjustCharacterVitals(t *testing.T) {
	t.Parallel()
	r := newRestTable(t)
	call := func(u *user) func(badIDs) error {
		return func(ids badIDs) error {
			_, err := u.play.AdjustCharacterVitals(t.Context(), connect.NewRequest(&playv1.AdjustCharacterVitalsRequest{
				CampaignId: r.campaign, CharacterId: ids.character, IdempotencyKey: ids.key,
			}))
			return err
		}
	}
	wantReadingOrder(t, reactRefusal{code: connect.CodePermissionDenied, msg: "only the campaign's master can do this"}, call(r.master), call(r.ana))
}

func TestTheOrderOfTheRefusalsOfSpendingAHitDie(t *testing.T) {
	t.Parallel()
	r := newRestTable(t)
	call := func(u *user) func(badIDs) error {
		return func(ids badIDs) error {
			_, err := u.resource.SpendHitDice(t.Context(), connect.NewRequest(&playv1.SpendHitDiceRequest{
				CampaignId: r.campaign, CharacterId: ids.character, IdempotencyKey: ids.key, Faces: 10,
				Roll: &playv1.SpendHitDiceRequest_RollInApp{RollInApp: true},
			}))
			return err
		}
	}
	wantReadingOrder(t, reactRefusal{code: connect.CodeNotFound, msg: "campaign not found"}, call(r.ana), call(r.h.newUser("Zed")))
}

func TestTheOrderOfTheRefusalsOfRecoveringSlots(t *testing.T) {
	t.Parallel()
	r := newRecoveryTable(t)
	call := func(u *user) func(badIDs) error {
		return func(ids badIDs) error {
			_, err := u.resource.UseArcaneRecovery(t.Context(), connect.NewRequest(&playv1.UseArcaneRecoveryRequest{
				CampaignId: r.campaign, CharacterId: ids.character, IdempotencyKey: ids.key, Slots: []*playv1.SpellSlotBack{{Level: 1, Count: 1}},
			}))
			return err
		}
	}
	wantReadingOrder(t, reactRefusal{code: connect.CodeNotFound, msg: "campaign not found"}, call(r.ana), call(r.h.newUser("Zed")))
}
