-- +goose NO TRANSACTION
-- +goose Up
-- What an NPC's attacks from its stat block need. Production is live: every column only adds, with no row
-- rewritten, and every check only widens, so the code already deployed meets them without noticing. Running
-- it twice is safe.
--
-- An attack of a creature of the table is named "creature:<slug>@mesa#<slug of the attack>", up to 155
-- characters: the two checks on an attack's key go from 100 to 200, the limit of an action's key.
ALTER TABLE pending_damages
    DROP CONSTRAINT IF EXISTS pending_damages_key_length,
    ADD CONSTRAINT pending_damages_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 200);
ALTER TABLE roll_mode_requests
    DROP CONSTRAINT IF EXISTS roll_mode_requests_key_length,
    ADD CONSTRAINT roll_mode_requests_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 200);

-- The damage figures the master chose for the combatant's attacks, until the fight ends: "enlarged",
-- "small_or_medium_form" (both of the creature) and "two_hands:<attack key>" (of one attack).
ALTER TABLE combatants ADD COLUMN IF NOT EXISTS attack_figures TEXT[] NOT NULL DEFAULT '{}';

-- The kind of the figure the damage of a hit rolls, when it is not the first one ("two_hands", "thrown").
ALTER TABLE pending_damages ADD COLUMN IF NOT EXISTS figure TEXT NULL;
-- The check is a statement of its own: CockroachDB refuses a named check of a column that is there already.
ALTER TABLE pending_damages
    DROP CONSTRAINT IF EXISTS pending_damages_figure_length,
    ADD CONSTRAINT pending_damages_figure_length CHECK (figure IS NULL OR char_length(figure) BETWEEN 1 AND 100);

-- Which attack made a hold, and whether the hold itself gave the target Restrained.
ALTER TABLE combat_holds ADD COLUMN IF NOT EXISTS action_key TEXT NULL;
ALTER TABLE combat_holds ADD COLUMN IF NOT EXISTS restrained BOOL NOT NULL DEFAULT false;
ALTER TABLE combat_holds
    DROP CONSTRAINT IF EXISTS combat_holds_action_key_length,
    ADD CONSTRAINT combat_holds_action_key_length CHECK (action_key IS NULL OR char_length(action_key) BETWEEN 1 AND 200);

-- A hit whose text says something the app does not do offers the master a reminder.
ALTER TABLE hit_riders
    DROP CONSTRAINT IF EXISTS hit_riders_kind_valid,
    ADD CONSTRAINT hit_riders_kind_valid CHECK (kind IN ('open_hand', 'stunning_strike', 'creature', 'reminder'));

-- +goose Down
DELETE FROM hit_riders WHERE kind = 'reminder';
ALTER TABLE hit_riders
    DROP CONSTRAINT IF EXISTS hit_riders_kind_valid,
    ADD CONSTRAINT hit_riders_kind_valid CHECK (kind IN ('open_hand', 'stunning_strike', 'creature'));
ALTER TABLE combat_holds DROP COLUMN IF EXISTS action_key;
ALTER TABLE combat_holds DROP COLUMN IF EXISTS restrained;
ALTER TABLE pending_damages DROP COLUMN IF EXISTS figure;
ALTER TABLE combatants DROP COLUMN IF EXISTS attack_figures;
-- The rows the narrower check cannot hold go first.
DELETE FROM roll_mode_requests WHERE char_length(attack_key) > 100;
DELETE FROM pending_damages WHERE char_length(attack_key) > 100;
ALTER TABLE roll_mode_requests
    DROP CONSTRAINT IF EXISTS roll_mode_requests_key_length,
    ADD CONSTRAINT roll_mode_requests_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 100);
ALTER TABLE pending_damages
    DROP CONSTRAINT IF EXISTS pending_damages_key_length,
    ADD CONSTRAINT pending_damages_key_length CHECK (char_length(attack_key) BETWEEN 1 AND 100);
