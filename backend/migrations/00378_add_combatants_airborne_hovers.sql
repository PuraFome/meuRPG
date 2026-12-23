-- +goose Up
-- Whether a combatant is in the air (airborne) and whether it hovers (#1229). airborne is a fact of the combat: a creature
-- that flies may land. hovers is copied from the stat block when the creature joins, is summoned or takes a form. A row
-- that exists gets airborne from its speeds, as a new one does: a fly speed at least as good as the walking one. hovers
-- stays false. Booleans only; no personal data.
--
-- The columns only add, IF NOT EXISTS, so running the migration twice does not fail. The UPDATE reads only the speeds: a
-- second run would lift again a creature that landed since the first.
ALTER TABLE combatants
    ADD COLUMN IF NOT EXISTS airborne BOOL NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS hovers BOOL NOT NULL DEFAULT false;

UPDATE combatants SET airborne = true WHERE NOT airborne AND speed_fly_ft > 0 AND speed_fly_ft >= speed_ft;

-- +goose Down
ALTER TABLE combatants
    DROP COLUMN IF EXISTS hovers,
    DROP COLUMN IF EXISTS airborne;
