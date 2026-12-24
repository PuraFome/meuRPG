-- +goose NO TRANSACTION
-- +goose Up
-- read_by are, for a cast a combat left, the accounts of the players who read its caster
-- there as it ended: only they, the caster's player and the master read it and hear of it
-- (RN-10). NULL for every other cast: the usual rule. secret still keeps a cast to the
-- master.
ALTER TABLE spell_casts ADD COLUMN IF NOT EXISTS read_by UUID[] NULL;

-- ended_at is when an area stopped being on the map; NULL while it is.
ALTER TABLE spell_zones ADD COLUMN IF NOT EXISTS ended_at TIMESTAMPTZ NULL;

-- Erasing an account takes its ID out of read_by as well as out of audience (00380), in the
-- same statement (docs/privacy.md, "Delete the account"). Running it twice is safe. Each
-- statement commits by itself: the function reads the column the first one adds.

DROP TRIGGER IF EXISTS users_scrub_spell_casts ON users;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION users_scrub_spell_casts() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
DECLARE
    erased UUID;
BEGIN
    erased := (OLD).id; -- the parentheses are what CockroachDB needs to read a field of OLD
    UPDATE spell_casts
    SET audience = array_remove(audience, erased), read_by = array_remove(read_by, erased)
    WHERE campaign_id IN (SELECT campaign_id FROM campaign_members WHERE user_id = erased)
        AND (erased = ANY(audience) OR erased = ANY(read_by));
    RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER users_scrub_spell_casts
    BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION users_scrub_spell_casts();

-- +goose Down
-- The function goes back to the one of 00380.
DROP TRIGGER IF EXISTS users_scrub_spell_casts ON users;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION users_scrub_spell_casts() RETURNS TRIGGER
LANGUAGE plpgsql AS $$
DECLARE
    erased UUID;
BEGIN
    erased := (OLD).id; -- the parentheses are what CockroachDB needs to read a field of OLD
    UPDATE spell_casts
    SET audience = array_remove(audience, erased)
    WHERE campaign_id IN (SELECT campaign_id FROM campaign_members WHERE user_id = erased)
        AND erased = ANY(audience);
    RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER users_scrub_spell_casts
    BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION users_scrub_spell_casts();

ALTER TABLE spell_zones DROP COLUMN IF EXISTS ended_at;
ALTER TABLE spell_casts DROP COLUMN IF EXISTS read_by;
