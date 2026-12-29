package play

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/wall"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A zone as the engine reads it: the row, its squares as a set and the turn each creature was last
// hit on. Everything that changes a zone goes through the helpers of this file, so the squares
// and the origin stay in step.

// zone is a spell_zones row with its parts read.
type zone struct {
	row playdb.SpellZone
	def zonedef.Def
	// squares are what the area covers, and laid what the row keeps: the same, except for an area that asks who is near
	// it, whose row keeps the near squares (zonedef/near.go).
	squares []grid.Square
	laid    []grid.Square
	in      map[grid.Square]bool
	marks   map[string]string
	// wall is how a wall zone was laid, nil for any other zone.
	// reach is the squares within 10 ft of its damaging side, and the wall itself (play/wall, zones_wall.go), or the squares
	// near an area that asks who is near it.
	wall  *wall.Spec
	reach map[grid.Square]bool
	// members is who is in the area of a combat without a map, which has no square; nil on a map.
	members *zonedef.Members
}

// inside says whether the creature is inside the area: listed without a map, any square of its space on one of the
// area's on a map. cs are for a rider's mount.
func (z *zone) inside(cs []playdb.Combatant, who playdb.Combatant) bool {
	if z.members != nil {
		return z.members.Inside(who.ID)
	}
	return placed(who) && spaceOf(cs, who).Any(z.has)
}

// near says whether the creature is near the area: listed in its second group without a map, any square of its space
// on one of the near squares on a map. A wall's damaging side is hurtsAtEnd's.
func (z *zone) near(cs []playdb.Combatant, who playdb.Combatant) bool {
	if z.members != nil {
		return z.members.Near(who.ID)
	}
	return z.def.NearFt > 0 && placed(who) && spaceOf(cs, who).Any(func(sq grid.Square) bool { return z.reach[sq] })
}

func (z *zone) origin() grid.Square {
	return grid.Square{Col: int(z.row.OriginCol), Row: int(z.row.OriginRow)}
}

// has says whether the zone covers the square.
func (z *zone) has(sq grid.Square) bool { return z.in[sq] }

// readZone reads a row; ok is false for a zone of a spell the catalog no longer knows.
func readZone(row playdb.SpellZone) (*zone, bool) {
	def, ok := zonedef.Of(row.SpellKey)
	if !ok {
		def, ok = zonedef.FromStored(row.Def) // the table's own spell
	}
	if !ok {
		return nil, false
	}
	z := &zone{
		row: row, def: def, marks: map[string]string{}, wall: wall.OfRow(row.WallSide, row.WallDx, row.WallDy, row.WallLengthFt),
		members: zonedef.ReadMembers(row.Members),
	}
	z.setSquares(zonedef.SquaresOfJSON(row.Squares))
	_ = json.Unmarshal(row.HitMarks, &z.marks) // a value this package wrote
	return z, true
}

// zoneChanged notes that the change put, moved or took away the zone: when it changes what is seen, write tells the
// fog after the commit.
func (c *combatTx) zoneChanged(z *zone) {
	if z != nil && z.def.Sight != zonedef.SightNone && z.members == nil { // without a map nothing is seen: the master judges
		c.zonesMoved = true
	}
}

// sizeFt is the size of the zone as it was cast: the catalog's, grown by the slot.
func (z *zone) sizeFt() int { return z.def.SizeAt(z.def.Level, int(z.row.SlotLevel)) }

// ownerGone tells the fog that the zones of a combatant that leaves the combat go with it.
func (c *combatTx) ownerGone(ctx context.Context, ownerID string) error {
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	for _, z := range owned(zs, ownerID) {
		c.zoneChanged(z)
	}
	return nil
}

func (z *zone) setSquares(sq []grid.Square) {
	z.laid = sq
	z.squares, z.reach = z.def.Covered(z.origin(), sq)
	z.in = make(map[grid.Square]bool, len(z.squares))
	for _, s := range z.squares {
		z.in[s] = true
	}
	if z.wall != nil {
		z.reach = z.wall.Reach(z.origin(), sq)
	}
}

// listZones reads the zones of the combat, oldest first.
func listZones(ctx context.Context, c *combatTx) ([]*zone, error) {
	return readZonesOf(ctx, c.q, c.enc.ID)
}

// readZonesOf reads the zones of a combat.
func readZonesOf(ctx context.Context, q *playdb.Queries, encounterID string) ([]*zone, error) {
	rows, err := q.ListSpellZones(ctx, encounterID)
	if err != nil {
		return nil, fmt.Errorf("list the spell zones: %w", err)
	}
	return zonesOfRows(rows), nil
}

// zonesOfRows reads rows into zones, leaving out the ones of a spell the catalog does not know.
func zonesOfRows(rows []playdb.SpellZone) []*zone {
	out := make([]*zone, 0, len(rows))
	for _, row := range rows {
		if z, ok := readZone(row); ok {
			out = append(out, z)
		}
	}
	return out
}

// place writes where the zone stands now: its origin and the squares it covers there.
func (z *zone) place(ctx context.Context, c *combatTx, origin grid.Square, squares []grid.Square) error {
	if c.ending != nil { // the drift, which the undo of the end puts back
		c.ending.back.Areas = append(c.ending.back.Areas, playdb.SetSpellZonePlaceParams{ID: z.row.ID, OriginCol: z.row.OriginCol, OriginRow: z.row.OriginRow, Squares: z.row.Squares})
	}
	z.row.OriginCol, z.row.OriginRow = clamp32(origin.Col, 0, math.MaxInt32), clamp32(origin.Row, 0, math.MaxInt32)
	z.setSquares(squares)
	z.row.Squares = zonedef.SquaresToJSON(squares)
	c.zoneChanged(z)
	if err := c.q.SetSpellZonePlace(ctx, playdb.SetSpellZonePlaceParams{
		ID: z.row.ID, OriginCol: z.row.OriginCol, OriginRow: z.row.OriginRow, Squares: z.row.Squares,
	}); err != nil {
		return fmt.Errorf("move the spell zone: %w", err)
	}
	return nil
}

// turnMark names a turn: the round and the current combatant (setCurrent keeps the marks with it). A creature is hit
// once by a zone for each turn mark.
func turnMark(round int32, leader string) string { return strconv.Itoa(int(round)) + ":" + leader }

// hitOn says whether the zone already caught the creature on the turn.
func (z *zone) hitOn(who, mark string) bool { return z.marks[who] == mark }

// markHit writes that the zone caught the creature on the turn; with an empty mark it forgets the creature.
func (z *zone) markHit(ctx context.Context, c *combatTx, who, mark string) error {
	was := z.marks[who]
	z.marks[who] = mark
	if mark == "" {
		delete(z.marks, who)
	}
	if c.caught != nil && mark != "" {
		c.caught.marked = append(c.caught.marked, zonemove.Mark{Zone: z.row.ID, Who: who, Turn: mark, Was: was})
	}
	return z.writeMarks(ctx, c)
}

// writeMarks writes the turns the zone last caught each creature on.
func (z *zone) writeMarks(ctx context.Context, c *combatTx) error {
	body, _ := json.Marshal(z.marks) // strings cannot fail to encode
	if err := c.q.SetSpellZoneHitMarks(ctx, playdb.SetSpellZoneHitMarksParams{ID: z.row.ID, HitMarks: body}); err != nil {
		return fmt.Errorf("mark the creature the zone hit: %w", err)
	}
	return nil
}

// unmarkZoneHit takes back the mark that the zone caught the creature on the turn. A catch with no mark (Spike Growth), and a
// zone that ended, have none.
func unmarkZoneHit(ctx context.Context, c *combatTx, zoneID, who, mark, was string) error {
	return markZones(ctx, c, who, was, func(z *zone) bool { return mark != "" && z.row.ID == zoneID && z.hitOn(who, mark) })
}

// markZones is markHit on each zone of the combat that takes picks.
func markZones(ctx context.Context, c *combatTx, who, mark string, takes func(*zone) bool) error {
	zs, err := listZones(ctx, c)
	for _, z := range zs {
		if err == nil && takes(z) {
			err = z.markHit(ctx, c, who, mark)
		}
	}
	return err
}

// owned are the zones of the combatant.
func owned(zs []*zone, owner string) []*zone {
	return slices.DeleteFunc(slices.Clone(zs), func(z *zone) bool { return z.row.OwnerID != owner })
}

// withZoneTerrain adds the difficult terrain the areas spells keep on the map make to the terrain of the map, in
// layers of their own (a flag that ignores the map's difficult terrain does not ignore them): the ground's and, for
// the areas that fill their volume (Web), the air's.
func (s *Service) withZoneTerrain(ctx context.Context, tx pgx.Tx, enc playdb.Encounter, t grid.Terrain) (grid.Terrain, error) {
	if enc.ID == "" || enc.Status != statusActive {
		return t, nil
	}
	q := s.queries
	if tx != nil {
		q = q.WithTx(tx)
	}
	zs, err := readZonesOf(ctx, q, enc.ID)
	if err != nil {
		return grid.Terrain{}, err
	}
	var ground, air []grid.Square
	for _, z := range zs {
		switch {
		case z.def.FillsAir:
			air = append(air, z.squares...)
		case z.def.Difficult:
			ground = append(ground, z.squares...)
		}
	}
	t.ZoneDifficult, t.ZoneAir = grid.LayerOf(t.Grid, ground), grid.LayerOf(t.Grid, air)
	return t, nil
}
