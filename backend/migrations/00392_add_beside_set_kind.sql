-- +goose Up
-- The master said who stands beside a combatant in a combat without a map (`beside_set`, RN-25): the payload holds
-- combatant IDs only. The row is secret and has no line in the combat log. No personal data.
INSERT INTO session_event_kinds (kind) VALUES
    ('beside_set')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'beside_set';
DELETE FROM session_event_kinds WHERE kind = 'beside_set';
