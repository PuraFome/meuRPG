-- +goose Up
-- A spell that keeps an area in a combat without a map has no squares: the zone lists who is in it.
-- NULL is a zone on a map. An array is a zone without one, [{"id": "<combatant id>", "near": <bool>}], at most 200,
-- where "near" is the second group (the burning side of a wall, the creatures near a sphere). Such a row keeps
-- squares '[]' and origin 0,0. No personal data: ids and a boolean.
-- The check is named and dropped first, so the migration can run twice (00333).
ALTER TABLE spell_zones ADD COLUMN IF NOT EXISTS members JSONB NULL;
ALTER TABLE spell_zones DROP CONSTRAINT IF EXISTS spell_zones_members_valid;
ALTER TABLE spell_zones ADD CONSTRAINT spell_zones_members_valid
    CHECK (members IS NULL OR (jsonb_typeof(members) = 'array' AND jsonb_array_length(members) <= 200));

-- +goose Down
-- A zone without a map is nothing to the code before this one: those rows go first.
DELETE FROM spell_zones WHERE members IS NOT NULL;
ALTER TABLE spell_zones DROP CONSTRAINT IF EXISTS spell_zones_members_valid;
ALTER TABLE spell_zones DROP COLUMN IF EXISTS members;
