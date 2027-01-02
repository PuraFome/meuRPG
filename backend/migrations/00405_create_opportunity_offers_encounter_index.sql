-- +goose Up
-- The offers of a combat in any state, for the read of a fight: ListWaitingOpportunityOffers reads those that wait for
-- an answer or whose damage is still open.
CREATE INDEX IF NOT EXISTS opportunity_offers_encounter_id_idx
    ON opportunity_offers (encounter_id);

-- +goose Down
DROP INDEX IF EXISTS opportunity_offers_encounter_id_idx;
