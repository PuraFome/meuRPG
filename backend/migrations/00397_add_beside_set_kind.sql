-- +goose Up
-- Who stands beside whom changed in a combat without a map, said by an event of its own (`beside_set`, RN-25): the
-- master's list, or a fall to 0 hit points that the event of its change cannot say. The payload holds combatant IDs
-- only. The row is secret and has no line in the combat log. No personal data.
INSERT INTO session_event_kinds (kind) VALUES
    ('beside_set')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'beside_set';
DELETE FROM session_event_kinds WHERE kind = 'beside_set';
