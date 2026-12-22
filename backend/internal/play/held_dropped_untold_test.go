package play

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// A change with no hints has nothing to tell a dropped question through: a drop by the delete queries logs an error, and a store
// refuses to forget, so its caller's change rolls back.

func TestADropWithNobodyToTellLogsAnError(t *testing.T) {
	t.Parallel()
	var logged bytes.Buffer
	env := gateEnv{log: slog.New(slog.NewTextHandler(&logged, nil))}
	if err := dropped(t.Context(), env, playdb.DeleteInspirationHoldRow{CampaignID: "Zorvak4321"}); err != nil {
		t.Fatalf("dropped() error = %v; want the player's call to go on", err)
	}
	if got := logged.String(); !strings.Contains(got, "level=ERROR") || !strings.Contains(got, "Zorvak4321") {
		t.Errorf("logged %q, want one error naming the campaign", got)
	}
}

func TestAStoreWithNoHintsRefusesToForget(t *testing.T) {
	t.Parallel()
	err := heldStores{}.forget(t.Context(), heldRoll{ID: "Zorvak4321"})
	if !errors.Is(err, errHeldWithoutHints) {
		t.Errorf("forget() error = %v, want %v", err, errHeldWithoutHints)
	}
}
