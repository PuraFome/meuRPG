-- +goose Up
-- The master corrects an initiative (#1668). initiative_next is the total that waits for the round to change, NULL when
-- none waits. initiative_corrected is NULL until a corrected total has been in force (a first correction that waits
-- leaves it NULL), true while no turn of its own has begun under the total, false once one has. initiative_corrected is also the kind of the event of the correction, in the
-- combat's history. No personal data. Production is live: it only adds, so running the migration twice is safe.
ALTER TABLE combatants ADD COLUMN IF NOT EXISTS initiative_next INT4 NULL;
ALTER TABLE combatants ADD COLUMN IF NOT EXISTS initiative_corrected BOOL NULL;

INSERT INTO session_event_kinds (kind) VALUES
    ('initiative_corrected')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'initiative_corrected';
DELETE FROM session_event_kinds WHERE kind = 'initiative_corrected';
ALTER TABLE combatants DROP COLUMN IF EXISTS initiative_corrected;
ALTER TABLE combatants DROP COLUMN IF EXISTS initiative_next;
