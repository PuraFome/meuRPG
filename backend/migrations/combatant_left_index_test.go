package migrations

import "testing"

// TestCombatantLeftIndexMigration: 00403 adds the index of a combat's removals, and coming down drops it.
func TestCombatantLeftIndexMigration(t *testing.T) {
	t.Parallel()
	db := freshDatabase(t)
	ctx := t.Context()
	provider, err := NewTestProvider(ctx, db)
	if err != nil {
		t.Fatalf("NewProvider() error = %v", err)
	}
	indexes := func(when string, want int) {
		t.Helper()
		var n int
		const query = `SELECT count(*) FROM pg_indexes WHERE tablename = 'session_events' AND indexname = 'session_events_left_idx'`
		if err := db.QueryRowContext(ctx, query).Scan(&n); err != nil || n != want {
			t.Errorf("%s: session_events_left_idx = %d (%v), want %d", when, n, err, want)
		}
	}
	if _, err := provider.UpTo(ctx, 402); err != nil {
		t.Fatalf("UpTo(402) error = %v", err)
	}
	indexes("before 00403", 0)
	if _, err := provider.UpTo(ctx, 403); err != nil {
		t.Fatalf("UpTo(403) error = %v", err)
	}
	indexes("after Up", 1)
	if _, err := provider.DownTo(ctx, 402); err != nil {
		t.Fatalf("DownTo(402) error = %v", err)
	}
	indexes("after Down", 0)
}
