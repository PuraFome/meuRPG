-- +goose Up
-- A Perception check of a scene may not rely on sight ("Pela audição ou pelo olfato"): the light where the character
-- stands does not count.
--
-- Production is live: the column only adds, false in every row that exists, so running the migration twice is safe.
ALTER TABLE scene_actions ADD COLUMN IF NOT EXISTS not_by_sight BOOL NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE scene_actions DROP COLUMN IF EXISTS not_by_sight;
