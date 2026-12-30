-- +goose Up
-- The removals of a combat (#1662), in order, for Encounter.left_characters. Partial: few events are removals. The query
-- must be written as it is in ListCombatantRemovals for the index to serve it.
-- PostgreSQL reads it with an index scan of this index and no sort.
-- CockroachDB reads it with a scan of this index and an index join.
CREATE INDEX IF NOT EXISTS session_events_left_idx
    ON session_events (encounter_id, seq)
    WHERE kind = 'combatant_removed';

-- +goose Down
DROP INDEX IF EXISTS session_events_left_idx;
