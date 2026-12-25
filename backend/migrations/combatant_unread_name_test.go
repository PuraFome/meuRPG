package migrations

import (
	"fmt"
	"testing"
)

// TestCombatantUnreadNameMigration: 00401 gives a combatant the name of a copy no player has read, NULL for every row
// that exists, and coming down drops it.
func TestCombatantUnreadNameMigration(t *testing.T) {
	t.Parallel()
	db := freshDatabase(t)
	ctx := t.Context()
	provider, err := NewTestProvider(ctx, db)
	if err != nil {
		t.Fatalf("NewProvider() error = %v", err)
	}
	if _, err := provider.UpTo(ctx, 400); err != nil {
		t.Fatalf("UpTo(400) error = %v", err)
	}
	scan := func(query string, dest ...any) {
		t.Helper()
		if err := db.QueryRowContext(ctx, query).Scan(dest...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	var user, campaign, session, character, encounter, row string
	scan(`INSERT INTO users DEFAULT VALUES RETURNING id`, &user)
	scan(fmt.Sprintf(`INSERT INTO campaigns (name, xp_mode, created_by) VALUES ('Torre de Vidro', 'enemies', '%s') RETURNING id`, user), &campaign)
	scan(fmt.Sprintf(`INSERT INTO game_sessions (campaign_id, session_number, started_at) VALUES ('%s', 1, now()) RETURNING id`, campaign), &session)
	scan(fmt.Sprintf(`INSERT INTO characters (campaign_id, kind, name, sheet, master_user_id, created_at, updated_at)
		VALUES ('%s', 'minion', 'Goblin', '{}', '%s', now(), now()) RETURNING id`, campaign, user), &character)
	scan(fmt.Sprintf(`INSERT INTO encounters (game_session_id, name, status, grid_columns, grid_rows, created_at, mode)
		VALUES ('%s', 'No mapa', 'ended', 20, 10, now(), 'grid') RETURNING id`, session), &encounter)
	scan(fmt.Sprintf(`INSERT INTO combatants (encounter_id, character_id, label, kind, hidden, initiative_bonus, order_index, speed_ft, created_at, hp_current, hp_max, hp_temp)
		VALUES ('%s', '%s', 'Goblin 2', 'npc', true, 0, 0, 30, now(), 7, 7, 0) RETURNING id`, encounter, character), &row)

	if _, err := provider.UpTo(ctx, 401); err != nil {
		t.Fatalf("UpTo(401) error = %v", err)
	}
	var unread *string
	scan(fmt.Sprintf(`SELECT unread_name FROM combatants WHERE id = '%s'`, row), &unread)
	if unread != nil {
		t.Errorf("an old row has unread_name = %q, want NULL", *unread)
	}
	exec(t, db, fmt.Sprintf(`UPDATE combatants SET unread_name = 'Goblin' WHERE id = '%s'`, row))
	if _, err := provider.DownTo(ctx, 400); err != nil {
		t.Fatalf("DownTo(400) error = %v", err)
	}
	if _, err := provider.UpTo(ctx, 401); err != nil {
		t.Fatalf("second UpTo(401) error = %v", err)
	}
}
