-- +goose Up
-- The master edited who is in an area a spell keeps in a combat without a map: a session event.
INSERT INTO session_event_kinds (kind) VALUES
    ('spell_zone_members_set')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'spell_zone_members_set';
DELETE FROM session_event_kinds WHERE kind = 'spell_zone_members_set';
