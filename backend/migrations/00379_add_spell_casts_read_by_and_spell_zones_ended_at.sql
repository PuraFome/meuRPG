-- +goose Up
-- read_by are, for a cast a combat left, the accounts of the players who read its caster
-- there as it ended: only they, the caster's player and the master read it and hear of it
-- (RN-10). NULL for every other cast: the usual rule. secret still keeps a cast to the
-- master.
ALTER TABLE spell_casts ADD COLUMN IF NOT EXISTS read_by UUID[] NULL;

-- ended_at is when an area stopped being on the map; NULL while it is.
ALTER TABLE spell_zones ADD COLUMN IF NOT EXISTS ended_at TIMESTAMPTZ NULL;

-- Erasing an account takes its ID out of read_by, in the same statement, as
-- users_scrub_session_events does for the payloads (docs/privacy.md, "Delete the
-- account"). Written so that PostgreSQL and CockroachDB both accept it.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION users_scrub_spell_casts() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
DECLARE
    erased UUID;
BEGIN
    erased := (OLD).id; -- the parentheses are what CockroachDB needs to read a field of OLD
    UPDATE spell_casts
    SET read_by = array_remove(read_by, erased)
    WHERE campaign_id IN (SELECT m.campaign_id FROM campaign_members m WHERE m.user_id = erased)
        AND erased = ANY (read_by);
    RETURN OLD;
END
$$;
-- +goose StatementEnd

DROP TRIGGER IF EXISTS users_scrub_spell_casts ON users;
CREATE TRIGGER users_scrub_spell_casts
    BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION users_scrub_spell_casts();

-- +goose Down
DROP TRIGGER IF EXISTS users_scrub_spell_casts ON users;
DROP FUNCTION IF EXISTS users_scrub_spell_casts();
ALTER TABLE spell_zones DROP COLUMN IF EXISTS ended_at;
ALTER TABLE spell_casts DROP COLUMN IF EXISTS read_by;
