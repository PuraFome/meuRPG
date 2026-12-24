-- +goose Up
-- The offers a feature's push, pull or lasting effect opens on a hit (#869): kind 'feature', and turn_key, the turn
-- it was opened in (the offer ends with it).
ALTER TABLE hit_riders ADD COLUMN IF NOT EXISTS turn_key TEXT NULL;
ALTER TABLE hit_riders
    DROP CONSTRAINT IF EXISTS hit_riders_kind_valid,
    ADD CONSTRAINT hit_riders_kind_valid CHECK (kind IN ('open_hand', 'stunning_strike', 'creature', 'reminder', 'feature'));

-- +goose Down
DELETE FROM hit_riders WHERE kind = 'feature';
ALTER TABLE hit_riders
    DROP CONSTRAINT IF EXISTS hit_riders_kind_valid,
    ADD CONSTRAINT hit_riders_kind_valid CHECK (kind IN ('open_hand', 'stunning_strike', 'creature', 'reminder'));
ALTER TABLE hit_riders DROP COLUMN IF EXISTS turn_key;
