-- +goose Up
-- unread_name is the name, without a number, of a copy no player has read yet: the numbering of the copies (play/copies)
-- reads it. NULL once the copy was shown, and for every other combatant. A row that exists is NULL: it counts as read.
-- Production is live: the column only adds, so running the migration twice is safe.
ALTER TABLE combatants ADD COLUMN IF NOT EXISTS unread_name TEXT NULL;

-- +goose Down
ALTER TABLE combatants DROP COLUMN IF EXISTS unread_name;
