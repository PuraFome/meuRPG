-- +goose Up
-- A held roll that is forgotten with no answer ends the wait of the Cutting Words lines that cut it: a session event.
INSERT INTO session_event_kinds (kind) VALUES
    ('held_roll_dropped')
ON CONFLICT (kind) DO NOTHING;

-- +goose Down
DELETE FROM session_events WHERE kind = 'held_roll_dropped';
DELETE FROM session_event_kinds WHERE kind = 'held_roll_dropped';
