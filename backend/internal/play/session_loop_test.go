package play

import (
	"errors"
	"slices"
	"testing"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/platform/sessiontell"
)

// openWriter is one caller of the write that follows the open session: write runs it on Toren's table, appending to seen the
// session each run of its function was given ("" for none). The switch gives no function to count.
type openWriter struct {
	name    string
	counted bool
	write   func(t *testing.T, a *armed, seen *[]string) error
}

func openWriters() []openWriter {
	return []openWriter{
		{"txOrNone", true, func(t *testing.T, a *armed, seen *[]string) error {
			t.Helper()
			return a.h.svc.txOrNone(t.Context(), a.campaignID, func(_ pgx.Tx, h *hints, sessionID string) error {
				*seen = append(*seen, sessionID)
				h.touch()
				return nil
			})
		}},
		{"InSession", true, func(t *testing.T, a *armed, seen *[]string) error {
			t.Helper()
			return a.h.svc.InSession(t.Context(), a.campaignID, func(_ pgx.Tx, tl sessiontell.Tell) error {
				st, ok := tl.(*SessionTell)
				if !ok {
					return errors.New("not a SessionTell")
				}
				*seen = append(*seen, st.sessionID)
				tl.XPChanged()
				return nil
			})
		}},
		{"SetRevivifyBlocked", false, func(t *testing.T, a *armed, _ *[]string) error {
			t.Helper()
			return a.switchRaw(t, switchCharacter(a.toren.GetId()), true)
		}},
	}
}

func (a *armed) openSessionID(t *testing.T) string {
	t.Helper()
	open, err := a.h.svc.queries.GetOpenGameSession(t.Context(), a.campaignID)
	if err != nil {
		t.Fatalf("GetOpenGameSession() error = %v", err)
	}
	return open.ID
}

func (a *armed) torenBlocked(t *testing.T) bool {
	t.Helper()
	var blocked bool
	if err := a.h.pool.QueryRow(t.Context(), `SELECT revivify_blocked FROM characters WHERE id = $1`, a.toren.GetId()).Scan(&blocked); err != nil {
		t.Fatalf("read the switch: %v", err)
	}
	return blocked
}

func wantRuns(t *testing.T, w openWriter, seen []string, want ...string) {
	t.Helper()
	if w.counted && !slices.Equal(seen, want) {
		t.Errorf("the write ran on the sessions %q, want %q", seen, want)
	}
}

// The session read ends before the lock and another opens: the write runs once, on the new one, and tells it.
func TestAnOpenSessionWriteRunsOnTheSessionThatOpenedBeforeTheLock(t *testing.T) {
	t.Parallel()
	for _, w := range openWriters() {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			a := newVigil(t)
			first := a.openSessionID(t)
			var moved int64
			a.h.svc.afterSessionRead = func(string) {
				a.h.svc.afterSessionRead = nil
				endAndStart(t, a, true)
				moved = a.h.hintSeq(t, first)
			}
			var seen []string
			if err := w.write(t, a, &seen); err != nil {
				t.Fatalf("the write: error = %v", err)
			}
			second := a.openSessionID(t)
			wantRuns(t, w, seen, second)
			if got := a.h.hintSeq(t, first); got != moved {
				t.Errorf("hint_seq of the ended session = %d, want %d", got, moved)
			}
			if got := a.h.hintSeq(t, second); got != 1 {
				t.Errorf("hint_seq of the new session = %d, want 1", got)
			}
		})
	}
}

// The session read ends before the lock and none opens: the write runs once, with no session.
func TestAnOpenSessionWriteRunsWithNoSessionWhenNoneOpensAfterTheRead(t *testing.T) {
	t.Parallel()
	for _, w := range openWriters() {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			a := newVigil(t)
			first := a.openSessionID(t)
			var moved int64
			a.h.svc.afterSessionRead = func(string) {
				a.h.svc.afterSessionRead = nil
				endAndStart(t, a, false)
				moved = a.h.hintSeq(t, first)
			}
			var seen []string
			if err := w.write(t, a, &seen); err != nil {
				t.Fatalf("the write: error = %v", err)
			}
			wantRuns(t, w, seen, "")
			if got := a.h.hintSeq(t, first); got != moved {
				t.Errorf("hint_seq of the ended session = %d, want %d", got, moved)
			}
			if !w.counted && !a.torenBlocked(t) {
				t.Error("the switch was not written")
			}
		})
	}
}

// The session changes at every read: the write gives up after three reads, and nothing of it ran.
func TestAnOpenSessionWriteGivesUpWhenTheSessionKeepsChanging(t *testing.T) {
	t.Parallel()
	for _, w := range openWriters() {
		t.Run(w.name, func(t *testing.T) {
			t.Parallel()
			a := newVigil(t)
			reads := 0
			var change func(string)
			change = func(string) {
				reads++
				a.h.svc.afterSessionRead = nil
				endAndStart(t, a, true)
				a.h.svc.afterSessionRead = change
			}
			a.h.svc.afterSessionRead = change
			var seen []string
			err := w.write(t, a, &seen)
			a.h.svc.afterSessionRead = nil
			wantPlainRefusal(t, "the write", err, connect.CodeAborted, "the session keeps changing: try again")
			if reads != 3 {
				t.Errorf("the open session was read %d times, want 3", reads)
			}
			wantRuns(t, w, seen)
			if !w.counted && a.torenBlocked(t) {
				t.Error("the switch was written")
			}
			if got := a.h.hintSeq(t, a.openSessionID(t)); got != 0 {
				t.Errorf("hint_seq of the open session = %d, want 0", got)
			}
		})
	}
}

// wantPlainRefusal is wantRefusal for a refusal that carries no detail.
func wantPlainRefusal(t *testing.T, call string, err error, code connect.Code, msg string) {
	t.Helper()
	wantRefusal(t, call, err, code, msg)
	if ce, ok := errors.AsType[*connect.Error](err); ok && len(ce.Details()) != 0 {
		t.Errorf("%s: %d details, want none", call, len(ce.Details()))
	}
}
