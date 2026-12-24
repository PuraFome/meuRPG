-- +goose Up
-- The longest attack key a row can have (#868): a cantrip made with a weapon is a spell's key, "@" and the weapon
-- line's key. The same limit as rules.MaxAttackKeyLen. The checks only get wider, so every row passes them and running
-- the migration twice does not fail.
ALTER TABLE pending_damages
    DROP CONSTRAINT IF EXISTS pending_damages_key_length,
    ADD CONSTRAINT pending_damages_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 200);
ALTER TABLE roll_mode_requests
    DROP CONSTRAINT IF EXISTS roll_mode_requests_key_length,
    ADD CONSTRAINT roll_mode_requests_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 200);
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
-- A row with a longer key would stop the narrower check: those rows go first. A reaction window of such a damage goes with
-- it (ON DELETE CASCADE) and an opportunity offer lets go of it (ON DELETE SET NULL).
DELETE FROM pending_damages WHERE char_length(attack_key) > 100;
DELETE FROM roll_mode_requests WHERE char_length(attack_key) > 100;
ALTER TABLE pending_damages
    DROP CONSTRAINT IF EXISTS pending_damages_key_length,
    ADD CONSTRAINT pending_damages_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 100);
ALTER TABLE roll_mode_requests
    DROP CONSTRAINT IF EXISTS roll_mode_requests_key_length,
    ADD CONSTRAINT roll_mode_requests_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 100);
