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

-- +goose Down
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
