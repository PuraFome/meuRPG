package play

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The queries of spell_zones as the revision before migration 00389 sends them (copied from the code sqlc
// generated from queries_zones.sql then). They name their columns, so they do not see `members`.
const (
	previousZoneColumns = `id, encounter_id, owner_id, spell_key, cast_id, slot_level, origin_col, origin_row, squares, save_ability, save_dc, damage_dice, damage_type, concentration, started_round, ends_round, hit_marks, created_at, def, wall_side, wall_dx, wall_dy, wall_length_ft`
	previousInsertZone  = `INSERT INTO spell_zones (
    encounter_id, owner_id, spell_key, cast_id, slot_level, origin_col, origin_row, squares,
    save_ability, save_dc, damage_dice, damage_type, concentration, started_round, ends_round, created_at, def,
    wall_side, wall_dx, wall_dy, wall_length_ft
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21)
RETURNING ` + previousZoneColumns
	previousListZones = `SELECT ` + previousZoneColumns + ` FROM spell_zones
WHERE encounter_id = $1
ORDER BY created_at, id`
	previousGetZone = `SELECT ` + previousZoneColumns + ` FROM spell_zones
WHERE id = $1 AND encounter_id = $2`
)

// scanPreviousZone reads a row as the revision before does.
func scanPreviousZone(row pgx.Row) (playdb.SpellZone, error) {
	var z playdb.SpellZone
	err := row.Scan(&z.ID, &z.EncounterID, &z.OwnerID, &z.SpellKey, &z.CastID, &z.SlotLevel, &z.OriginCol, &z.OriginRow, &z.Squares,
		&z.SaveAbility, &z.SaveDc, &z.DamageDice, &z.DamageType, &z.Concentration, &z.StartedRound, &z.EndsRound, &z.HitMarks,
		&z.CreatedAt, &z.Def, &z.WallSide, &z.WallDx, &z.WallDy, &z.WallLengthFt)
	return z, err
}

// insertPreviousZone lays a zone as the revision before does, then lists a creature in it, as a combat without a
// map does from 00389 on.
func insertPreviousZone(t *testing.T, c *cave, encounterID, spell string) playdb.SpellZone {
	t.Helper()
	owner := c.id(t, "Toren")
	row, err := scanPreviousZone(c.h.pool.QueryRow(t.Context(), previousInsertZone,
		encounterID, owner, spell, "cast-"+spell, int32(2), int32(0), int32(0), []byte(`[]`),
		"dex", int32(13), "2d6", "fire", true, int32(1), nil, time.Now(), nil,
		"", int16(0), int16(0), int32(0)))
	if err != nil {
		t.Fatalf("insert the zone of %s: %v", spell, err)
	}
	c.execSQL(t, `UPDATE spell_zones SET members = jsonb_build_array(jsonb_build_object('id', $1::text, 'near', false)) WHERE id = $2`, owner, row.ID)
	return row
}

// A roll back leaves zones without squares in the table. The revision before reads them: a Web holds nobody, and
// the zone of a spell it does not know is left out.
func TestAZoneWithoutSquaresIsReadByTheRevisionBefore(t *testing.T) {
	t.Parallel()
	c := druidCave(t)
	e := c.zoneFight(t)
	web := insertPreviousZone(t, c, e.GetId(), webKey)
	insertPreviousZone(t, c, e.GetId(), "spell:flaming-sphere")

	rows, err := c.h.pool.Query(t.Context(), previousListZones, e.GetId())
	if err != nil {
		t.Fatalf("list the zones: %v", err)
	}
	listed, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (playdb.SpellZone, error) { return scanPreviousZone(r) })
	if err != nil || len(listed) != 2 {
		t.Fatalf("listed %d zones (%v), want 2", len(listed), err)
	}
	if zs := zonesOfRows(listed); len(zs) != 1 || zs[0].row.ID != web.ID {
		t.Fatalf("the zones read = %d, want the Web's alone", len(zs))
	}
	got, err := scanPreviousZone(c.h.pool.QueryRow(t.Context(), previousGetZone, web.ID, e.GetId()))
	if err != nil {
		t.Fatalf("get the Web's zone: %v", err)
	}
	z, ok := readZone(got)
	if !ok || len(z.squares) != 0 || z.has(grid.Square{}) {
		t.Errorf("the Web's zone read = %v (%t), want a zone that covers no square", z, ok)
	}
}
