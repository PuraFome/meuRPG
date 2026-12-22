package play

import (
	"bytes"
	"errors"
	"log"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	charactersv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/characters/v1"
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

// lockedLog is a log that the server's requests write while the test reads it.
type lockedLog struct {
	mu  sync.Mutex
	out bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.out.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.out.String()
}

// captureLogs sends the default logger and the service's to one log until the test ends. The default logger is the process's,
// so its caller does not run in parallel.
func captureLogs(t *testing.T, h *harness) *lockedLog {
	t.Helper()
	logged := &lockedLog{}
	logger := slog.New(slog.NewTextHandler(logged, nil))
	old, out, flags, service := slog.Default(), log.Writer(), log.Flags(), h.svc.logger
	slog.SetDefault(logger)
	h.svc.logger = logger
	t.Cleanup(func() {
		slog.SetDefault(old)
		log.SetOutput(out)
		log.SetFlags(flags)
		h.svc.logger = service
	})
	return logged
}

// wantNoError checks nothing was logged as an error.
func wantNoError(t *testing.T, logged *lockedLog) {
	t.Helper()
	if got := logged.String(); strings.Contains(got, "level=ERROR") {
		t.Errorf("logged %q, want no error: there is nobody to tell by design", got)
	}
}

// The end of a session drops every NPC check hold, the open one and the settled one.
func TestTheEndOfASessionLogsNoErrorForItsNpcChecks(t *testing.T) {
	n := newNpcTable(t, charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL)
	settled, err := n.roll(t, 14, true)
	if err != nil || !settled.GetHeld() {
		t.Fatalf("the first RollNpcCheck() = %v, %v; want a held check", settled, err)
	}
	if _, err := n.skip(n.master, settled.GetCheck().GetHoldId(), newKey()); err != nil {
		t.Fatalf("SkipNpcCheckAsks() error = %v", err)
	}
	open, err := n.roll(t, 15, true)
	if err != nil || !open.GetHeld() {
		t.Fatalf("the second RollNpcCheck() = %v, %v; want a held check", open, err)
	}
	logged := captureLogs(t, n.h)
	n.master.end(t, n.session(t))
	if rows, _ := n.holdsOfTheCampaign(t, settled.GetCheck().GetHoldId(), open.GetCheck().GetHoldId()); rows != 0 {
		t.Fatalf("%d hold(s) after the session ended, want none", rows)
	}
	wantNoError(t, logged)
}

// A held check of an earlier session is dropped by the answer that finds it so.
func TestAStaleNpcCheckIsForgottenWithNoError(t *testing.T) {
	n := newNpcTable(t, charactersv1.CuttingWordsAsk_CUTTING_WORDS_ASK_ALL)
	stale := n.plant(t, n.campaignID, n.npcID, n.master.id, "npc_check", time.Now().Add(-48*time.Hour), n.bri, n.lia)
	logged := captureLogs(t, n.h)
	_, err := n.pass(n.master, stale, newKey())
	wantCode(t, "the master answers a stale check", err, connect.CodeNotFound)
	if _, ok := n.hold(t, stale); ok {
		t.Fatal("the stale check is still held")
	}
	wantNoError(t, logged)
}
