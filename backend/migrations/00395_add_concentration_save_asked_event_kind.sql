-- +goose Up
-- The concentration save the master asks is a session event, so the key of a retry finds what it did.
INSERT INTO session_event_kinds (kind) VALUES
    ('concentration_save_asked')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'concentration_save_asked';
DELETE FROM session_event_kinds WHERE kind = 'concentration_save_asked';
