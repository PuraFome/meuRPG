-- +goose Up
-- The same mark as scene_actions.not_by_sight, on a group check of Perception: false in every row that exists, so the
-- code before the column keeps working.
ALTER TABLE group_checks ADD COLUMN IF NOT EXISTS not_by_sight BOOL NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE group_checks DROP COLUMN IF EXISTS not_by_sight;
