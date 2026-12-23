-- +goose Up
-- The squares of its space a squeezing combatant does not hold (SRD 5.1, "Squeezing into a Smaller Space"), packed with the
-- square and the side they were worked out for, so a value for another place says nothing. 0 holds the whole space. A rider's
-- row carries its mount's value. Numbers only; no personal data.
--
-- The column only adds, IF NOT EXISTS, so running the migration twice does not fail.
ALTER TABLE combatants
    ADD COLUMN IF NOT EXISTS space_off BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE combatants
    DROP COLUMN IF EXISTS space_off;
