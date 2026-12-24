-- +goose Up
-- The conditions of a combatant that stand by themselves and that a lasting effect gives too: the effect's end leaves
-- them. Production is live: the column only adds, with a default, so the code already deployed meets it without
-- noticing. Running it twice is safe.
ALTER TABLE combatants ADD COLUMN IF NOT EXISTS own_conditions TEXT[] NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE combatants DROP COLUMN IF EXISTS own_conditions;
