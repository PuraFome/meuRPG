package play

import (
	"context"
	"fmt"

	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
)

// affectZone is what the cast of a spell that keeps an area does: it lays the zone, on the map or as
// the list of who is in it, and catches who is inside when the zone asks at the cast. Web also puts its
// effect on each creature inside, as a cast hits its targets.
func (f *castFlow) affectZone(ctx context.Context, def zonedef.Def) error {
	if def.KeepsCastHits {
		for i, t := range f.targs {
			if err := f.hitTarget(ctx, i, t, f.call.in); err != nil {
				return err
			}
		}
		if err := f.s.applyLastingSpell(ctx, f.c, f.cs, f.sp, f.slotLevel, f.caster, f.targs, f.abilityKey, &f.out.made); err != nil {
			return err
		}
	}
	z, err := f.s.createZone(ctx, f.c, f.caster, f.sp, f.slotLevel, f.out.made.CastID, f.plan, f.targs)
	if err != nil || z == nil {
		return err
	}
	return f.s.catchWhoIsInside(ctx, f.c, z, &f.out.made, f.sp.Dies)
}

// sealListed marks the event of a cast that laid its zone without a map. As for a placed area, the line is the players'
// without the hidden creatures listed, and only a hidden caster makes it the master's alone. They stay hidden: the
// master listed them.
func (f *castFlow) sealListed() {
	made := &f.out.made
	made.Secret, made.Listed = f.caster.Hidden, true
	for i := range made.Hits {
		t, _ := combatantByID(f.cs, made.Hits[i].Target)
		made.Hits[i].HiddenAtCast = t.Hidden
	}
}

// keptArea says the server placed the cast's area on the map, or kept who is inside without one (zonedef.Laid).
func (ev *actionEvent) keptArea() bool { return ev.Placed || ev.Listed }

// catchWhoIsInside catches each creature standing in the area of a zone that has just been cast, when the zone
// asks for it (Grease and Entangle): the ones that come in later are the business of the other triggers. extra is what
// the cast's options add to one roll: the first creature caught takes it.
func (s *Service) catchWhoIsInside(ctx context.Context, c *combatTx, z *zone, made *actionEvent, extra []link.Die) error {
	if !z.def.OnCast {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	mark := currentMark(c) + ":cast"
	for _, who := range cs {
		if !z.inside(cs, who) {
			continue
		}
		owner, _ := combatantByID(cs, z.row.OwnerID)
		caught := z.catches(owner, who, mark)
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyCast, mark: mark, round: c.enc.Round, made: made, extra: extra}, who.ID); err != nil {
			return err
		}
		if caught {
			extra = nil
		}
	}
	return nil
}

// createZone puts the area of the cast on the map, or, without one, keeps the listed creatures as who is in it. It runs
// after the concentration is set, so the zone the caster held before has already gone with it.
func (s *Service) createZone(ctx context.Context, c *combatTx, owner playdb.Combatant, sp link.Spell, slotLevel int, castID string, plan areaPlan, listed []playdb.Combatant) (*zone, error) {
	def, ok := zonedef.OfSpell(sp)
	if !ok {
		return nil, nil
	}
	content, err := s.contentOf(ctx, c)
	if err != nil {
		return nil, err
	}
	var ends *int32
	if rounds := content.SpellEffectRounds(sp.Key); rounds > 0 {
		ends = new(c.enc.Round + conv.Int32(rounds))
	}
	dice, dtype := zoneDamageOf(sp)
	switch {
	case !def.Burns() && def.Kind != zonedef.Spikes: // no damage: the web's fire is the master's to light
		dice, dtype = "", ""
	case dice == "":
		dice, dtype = def.Dice, def.DType
	}
	var members []byte // NULL on a map
	if isTheatre(c.enc) {
		members = def.Grouped(zonedef.Listed(idsOf(listed))).JSON()
	}
	wall := storedWall(plan.wall)
	dc := sp.CasterDC
	if dc == 0 {
		dc = sp.SaveDC
	}
	row, err := c.q.InsertSpellZone(ctx, playdb.InsertSpellZoneParams{
		EncounterID: c.enc.ID, OwnerID: owner.ID, SpellKey: sp.Key, CastID: castID, SlotLevel: clamp32(slotLevel, 0, 9),
		OriginCol: clamp32(plan.origin.Col, 0, 1<<30), OriginRow: clamp32(plan.origin.Row, 0, 1<<30), Squares: zonedef.SquaresToJSON(plan.kept()),
		SaveAbility: def.Save, SaveDc: clamp32(dc, 0, 40), DamageDice: dice, DamageType: dtype,
		Concentration: sp.Concentration, StartedRound: c.enc.Round, EndsRound: ends, CreatedAt: c.now, Def: zonedef.Stored(sp.Key, def),
		WallSide: wall.side, WallDx: wall.dx, WallDy: wall.dy, WallLengthFt: wall.lengthFt,
		Members: members,
	})
	if err != nil {
		return nil, fmt.Errorf("put the spell zone on the map: %w", err)
	}
	z, _ := readZone(row) // the spell's own definition: always known
	c.zoneChanged(z)
	return z, nil
}

// zoneDamageOf are the dice and the type of the damage a zone deals, as the cast's slot and the
// caster's pick made them; empty for a zone with no damage.
func zoneDamageOf(sp link.Spell) (dice, dtype string) {
	if len(sp.Damages) == 0 {
		return "", ""
	}
	d := sp.Damages[0]
	return fmt.Sprintf("%dd%d", d.Count, d.Sides), d.DamageType
}

// The reasons a zone's "ended" line gives, besides the duration (endDuration) and the master (endByMaster).
const (
	zoneEndConcentration = "concentration"          // the caster lost the concentration
	zoneEndReplaced      = "concentration_replaced" // the caster began another concentration spell
)

// endZonesOf ends the zones a combatant's concentration holds, with a line for each: why they ended. The rows stay,
// marked, and the change keeps their ids and their lines, so that the undo of the end gives them back (RN-22, RN-37).
func (s *Service) endZonesOf(ctx context.Context, c *combatTx, owner playdb.Combatant, reason string) error {
	rows, err := c.q.EndConcentrationZonesOf(ctx, playdb.EndConcentrationZonesOfParams{OwnerID: owner.ID, EndedAt: c.now})
	if err != nil {
		return fmt.Errorf("end the spell zones: %w", err)
	}
	for _, z := range zonesOfRows(spellZones(rows)) {
		c.zoneChanged(z)
		c.endedZones = append(c.endedZones, z.row.ID)
		if err := s.closeZoneWindows(ctx, c, z.row.ID, endConcentration); err != nil {
			return err
		}
		// Written now, not held for the end of the change: a concentration also ends outside the changes that
		// flush the lines of the zones (the vitals a character is brought to 0 by).
		line, err := insertEventID(ctx, c, eventLastingEnded, &c.actorUserID, nil, zoneEvent(z, c.enc.Round, owner.Hidden, "ended", reason))
		if err != nil {
			return err
		}
		c.endedLines = append(c.endedLines, line)
	}
	return nil
}
