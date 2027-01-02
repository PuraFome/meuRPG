-- The areas spells keep on the map (migration 00267).

-- name: InsertSpellZone :one
INSERT INTO spell_zones (
    encounter_id, owner_id, spell_key, cast_id, slot_level, origin_col, origin_row, squares,
    save_ability, save_dc, damage_dice, damage_type, concentration, started_round, ends_round, created_at, def,
    wall_side, wall_dx, wall_dy, wall_length_ft, members
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
RETURNING *;

-- name: ListSpellZones :many
-- The zones of a combat, oldest first. A zone that ended (with its concentration, out of time or by the master's hand) stays for the undo (ended_at) and is not
-- read here, nor by any other read of the live zones.
SELECT * FROM spell_zones
WHERE encounter_id = $1 AND ended_at IS NULL
ORDER BY created_at, id;

-- name: GetSpellZone :one
SELECT * FROM spell_zones
WHERE id = $1 AND encounter_id = $2 AND ended_at IS NULL;

-- name: SetSpellZonePlace :exec
-- A zone that moved: its point of origin and the squares it covers there.
UPDATE spell_zones
SET origin_col = $2, origin_row = $3, squares = $4
WHERE id = $1 AND ended_at IS NULL;

-- name: SetSpellZoneHitMarks :exec
UPDATE spell_zones
SET hit_marks = $2
WHERE id = $1 AND ended_at IS NULL;

-- name: EndSpellZone :exec
-- A zone whose time ran out, or that the master ended, is kept, marked, for the undo.
UPDATE spell_zones SET ended_at = $2 WHERE id = $1 AND ended_at IS NULL;

-- name: DeleteSpellZone :exec
DELETE FROM spell_zones WHERE id = $1;

-- name: DeleteSpellZonesOfCast :exec
-- The undo of a cast takes away the zone it made.
DELETE FROM spell_zones WHERE encounter_id = $1 AND cast_id = $2;

-- name: EndConcentrationZonesOf :many
-- The zones a caster's concentration holds end with it and are kept, marked, for the undo; the rows marked, oldest first.
WITH changed AS (
    UPDATE spell_zones
    SET ended_at = sqlc.arg(ended_at)::TIMESTAMPTZ
    WHERE owner_id = sqlc.arg(owner_id) AND concentration AND ended_at IS NULL
    RETURNING *
)
SELECT * FROM changed
ORDER BY created_at, id;

-- name: RestoreConcentrationZones :many
-- The undo gives back the zones that ended: one with a concentration only if its caster concentrates on its spell.
WITH changed AS (
    UPDATE spell_zones AS z
    SET ended_at = NULL
    WHERE z.encounter_id = sqlc.arg(encounter_id) AND z.id = ANY(sqlc.arg(ids)::UUID[]) AND z.ended_at IS NOT NULL
        AND (NOT z.concentration OR EXISTS (SELECT 1 FROM combatants AS cb WHERE cb.id = z.owner_id AND cb.concentration_spell = z.spell_key))
    RETURNING *
)
SELECT * FROM changed
ORDER BY created_at, id;

-- name: DeleteUnansweredZoneMoveWindow :exec
-- The undo of a move of an area by hand: a window its catches opened goes, unless it was answered.
DELETE FROM reaction_windows
WHERE id = sqlc.arg(id) AND encounter_id = sqlc.arg(encounter_id) AND status <> 'answered';

-- name: SetSpellZoneMembers :exec
-- Who is in an area of a combat without a map.
UPDATE spell_zones
SET members = $2
WHERE id = $1 AND ended_at IS NULL;
