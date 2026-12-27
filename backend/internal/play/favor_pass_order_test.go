package play

import (
	"testing"

	"connectrpc.com/connect"
)

// The order of the refusals of the calls that close an ask: who calls first, then the key, then the pass id.
func TestTheOrderOfTheRefusalsOfClosingAFavorPass(t *testing.T) {
	t.Parallel()
	f := newFavorParty(t)
	cancel := func(u *user, id, key string) error { _, err := f.cancelAs(u, id, key); return err }
	answer := func(u *user, id, key string) error { _, err := f.answerAs(u, id, true, key); return err }
	stranger := f.h.newUser("Zed")
	const badKey, badPass = "idempotency_key must be a UUID", "pass_id must be a UUID"
	for name, c := range map[string]struct {
		err  error
		code connect.Code
		msg  string
	}{
		"cancel by a stranger with a bad key":   {cancel(stranger, newKey(), "no"), connect.CodeNotFound, "campaign not found"},
		"cancel by a stranger with a bad pass":  {cancel(stranger, "no", newKey()), connect.CodeNotFound, "campaign not found"},
		"cancel with a bad key and a bad pass":  {cancel(f.ana, "no", "no"), connect.CodeInvalidArgument, badKey},
		"cancel with a bad pass":                {cancel(f.ana, "no", newKey()), connect.CodeInvalidArgument, badPass},
		"answer by a player with a bad key":     {answer(f.ana, newKey(), "no"), connect.CodePermissionDenied, "only the campaign's master can do this"},
		"answer by a player with a bad pass":    {answer(f.ana, "no", newKey()), connect.CodePermissionDenied, "only the campaign's master can do this"},
		"answer with a bad key and a bad pass":  {answer(f.master, "no", "no"), connect.CodeInvalidArgument, badKey},
		"answer with a bad pass":                {answer(f.master, "no", newKey()), connect.CodeInvalidArgument, badPass},
		"answer by a stranger with all of them": {answer(stranger, "no", "no"), connect.CodeNotFound, "campaign not found"},
	} {
		wantPlainRefusal(t, name, c.err, c.code, c.msg)
	}
}
