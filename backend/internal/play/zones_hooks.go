package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Where the zones are looked at: when a creature changes square (a walk, a jump, a push, a shove, the
// master's forced move, a placement), when a turn starts, and when the area itself moves (the caster
// walks with Spirit Guardians, Moonbeam is moved, Cloudkill drifts). A creature that comes into an
// area it was not in, or begins its turn inside, is caught (zones_trigger.go). The lines the catches
// write are held until the change's own event is written, so the log reads the move, then what it
// brought.

// zoneStep is a creature that changed square: where it stood (nil when it was not on the map) and
// the squares it went through, the last being where it stands now.
type zoneStep struct {
	who  string
	from *grid.Square
	path []grid.Square
	// travels says the creature crossed the squares to get there: a walk or a push.
	// A jump, a teleport and a placement do not cross them.
	travels bool
	space   grid.Space  // what the creature takes, moved along path; zero is one square
	was     *grid.Space // what it took before the step, when a ride changed it; nil is space on from
}

// currentMark is the turn that runs: the round and the first member of the group on turn.
func currentMark(c *combatTx) string {
	return turnMark(c.enc.Round, conv.OrZero(c.enc.CurrentCombatantID))
}

// zonesAfterSteps looks at the zones for creatures that changed square: the zones of a creature that
// moved follow it when they are centered on it, and the creatures that came into a zone are caught.
func (s *Service) zonesAfterSteps(ctx context.Context, c *combatTx, steps ...zoneStep) error {
	if isTheatre(c.enc) || c.enc.Status != statusActive || len(steps) == 0 {
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil || len(zs) == 0 {
		return err
	}
	mark := currentMark(c)
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	for _, st := range withRiders(cs, steps) {
		who, _ := combatantByID(cs, st.who) // one that is gone reads as one square
		st.space = spreadOf(cs, who, true)
		if st.was == nil {
			st.was = st.space.Before(st.from)
		}
		if err := s.followCaster(ctx, c, zs, st.who, mark, c.enc.Round, followMoved); err != nil {
			return err
		}
		for _, z := range zs {
			if err := s.zoneAfterStep(ctx, c, z, st, mark); err != nil {
				return err
			}
		}
	}
	return nil
}

// withRiders adds to the steps the rider of each creature that stepped: it went along on its mount's square, so it entered what the
// mount did (combat_mount.go, carryRider). A creature that has a step of its own keeps it.
func withRiders(cs []playdb.Combatant, steps []zoneStep) []zoneStep {
	out := slices.Clone(steps)
	for _, st := range steps {
		rider := riderOf(cs, st.who)
		if rider == nil || slices.ContainsFunc(steps, func(o zoneStep) bool { return o.who == rider.ID }) {
			continue
		}
		along := st
		along.who = rider.ID
		out = append(out, along)
	}
	return out
}

// zoneAfterStep catches the creature that stepped when the step brought it into the zone.
// Spike Growth hurts it for the squares it crossed instead.
func (s *Service) zoneAfterStep(ctx context.Context, c *combatTx, z *zone, st zoneStep, mark string) error {
	if z.def.kind == zoneSpikes {
		return s.spikeCatch(ctx, c, z, st)
	}
	if !st.space.EntersAfter(st.was, st.path, z.has) {
		return nil
	}
	return s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnter, mark: mark, round: c.enc.Round}, st.who)
}

// catchByID catches the creature with the id, as it stands now.
func (s *Service) catchByID(ctx context.Context, c *combatTx, k zoneCatch, id string) error {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	who, ok := combatantByID(cs, id)
	if !ok {
		return nil
	}
	k.who = who
	return s.catchZone(ctx, c, cs, k)
}

// zoneSquares are the squares a zone covers when it spreads from every square of the space, after the walls cut it.
func zoneSquares(z *zone, terrain grid.Terrain, from grid.Space) []grid.Square {
	return terrain.OpenAround(grid.Area{Shape: z.def.shape, SizeFt: z.sizeFt()}, from, z.def.corners)
}

// follow says why a zone centered on a creature is laid again.
type follow int

const (
	followMoved  follow = iota // the creature changed square: who the area now reaches is caught
	followGrew                 // it may take more squares where it stands: the same
	followResize               // the same with nobody caught: it shrank, or an undo
)

// followCaster lays the zones centered on a combatant on the squares it takes now.
func (s *Service) followCaster(ctx context.Context, c *combatTx, zs []*zone, ownerID, mark string, round int32, why follow) error {
	var mine []*zone
	for _, z := range owned(zs, ownerID) {
		if z.def.movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_FOLLOWS_CASTER {
			mine = append(mine, z)
		}
	}
	if len(mine) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	owner, ok := combatantByID(cs, ownerID)
	if !ok || !placed(owner) {
		return nil
	}
	terrain, err := s.terrainOf(ctx, c.tx, c.session.CampaignID, c.enc)
	if err != nil {
		return fmt.Errorf("read the terrain: %w", err)
	}
	for _, z := range mine {
		from := spaceOf(cs, owner)
		switch {
		case why == followResize:
			err = z.place(ctx, c, from.At, zoneSquares(z, terrain, from))
		case why == followMoved && z.origin() == from.At:
		default:
			err = s.relocate(ctx, c, z, terrain, from, mark, round)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// relayZones lays again the zones that follow a combatant, or its rider, whose size changed where it stands.
func (s *Service) relayZones(ctx context.Context, c *combatTx, ownerID string, why follow) error {
	if isTheatre(c.enc) || c.enc.Status != statusActive {
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil || len(zs) == 0 {
		return err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	ids := []string{ownerID}
	if rider := riderOf(cs, ownerID); rider != nil {
		ids = append(ids, rider.ID)
	}
	for _, id := range ids {
		if err := s.followCaster(ctx, c, zs, id, currentMark(c), c.enc.Round, why); err != nil {
			return err
		}
	}
	return nil
}

// reshape gives a combatant the numbers of its body and lays its zones again.
func (s *Service) reshape(ctx context.Context, c *combatTx, who playdb.Combatant, body link.Character, why follow) error {
	if err := applyBody(ctx, c, who, body); err != nil {
		return err
	}
	return s.relayZones(ctx, c, who.ID, why)
}

// relayZonesOfCharacter is relayZones, with nobody caught, where a form ended with only the vitals at hand.
func (s *Service) relayZonesOfCharacter(ctx context.Context, q *playdb.Queries, tx pgx.Tx, sessionID, campaignID, characterID string) error {
	enc, err := q.GetOpenEncounter(ctx, sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("find the open encounter: %w", err)
	}
	cs, err := q.ListCombatants(ctx, enc.ID)
	if err != nil {
		return fmt.Errorf("list the combatants: %w", err)
	}
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.Kind == kindPlayer && o.CharacterID == characterID })
	if i < 0 {
		return nil
	}
	c := &combatTx{q: q, tx: tx, session: playdb.GameSession{ID: sessionID, CampaignID: campaignID}, enc: enc}
	return s.relayZones(ctx, c, cs[i].ID, followResize)
}

// relocate puts a zone with its origin on the stored square of from, spread from its squares, and catches who it now
// covers and did not before.
func (s *Service) relocate(ctx context.Context, c *combatTx, z *zone, terrain grid.Terrain, from grid.Space, mark string, round int32) error {
	before := z.in
	was := func(sq grid.Square) bool { return before[sq] }
	if err := z.place(ctx, c, from.At, zoneSquares(z, terrain, from)); err != nil {
		return err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	for _, who := range cs {
		if !placed(who) || spaceOf(cs, who).Any(was) || !spaceOf(cs, who).Any(z.has) {
			continue
		}
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnter, mark: mark, round: round}, who.ID); err != nil {
			return err
		}
	}
	return nil
}

// zonesAtTurnStart is what the start of the turn of ids does to the zones: the ones whose time is out
// end, the ones that drift move, and each creature that starts its turn in a zone is caught.
func (s *Service) zonesAtTurnStart(ctx context.Context, c *combatTx, ids []string, round int32) error {
	if isTheatre(c.enc) || len(ids) == 0 {
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil || len(zs) == 0 {
		return err
	}
	if zs, err = s.endZonesOutOfTime(ctx, c, zs, ids, round); err != nil {
		return err
	}
	mark := turnMark(round, ids[0])
	if err := s.driftZones(ctx, c, zs, ids, mark, round); err != nil {
		return err
	}
	return s.catchWhoStarts(ctx, c, zs, ids, mark, round)
}

// endsOn says whether a creature that ends its turn on the space is caught by the zone: a square of it is inside the
// zone, or for a wall also within 10 feet of its damaging side.
func (z *zone) endsOn(s grid.Space) bool {
	if z.def.kind == zoneWall {
		return s.Any(z.hurtsAtEnd)
	}
	return s.Any(z.has)
}

// zonesAtTurnEnd is what the end of a creature's part of the turn does to the zones.
// Each zone that asks for the creatures that end their turn inside (Grease, Wall of Fire) opens its saving throw or its damage.
func (s *Service) zonesAtTurnEnd(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	if isTheatre(c.enc) || c.enc.Status != statusActive || !placed(who) {
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	zs = slices.DeleteFunc(zs, func(z *zone) bool { return !z.def.onTurnEnd })
	cs, err := mountsOf(ctx, c.q, c.enc.ID, who, zs)
	if err != nil {
		return err
	}
	mark := currentMark(c) + ":end"
	for _, z := range zs {
		if !z.endsOn(spaceOf(cs, who)) {
			continue
		}
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnd, mark: mark, round: c.enc.Round}, who.ID); err != nil {
			return err
		}
	}
	return nil
}

// endZonesOutOfTime ends the zones of the casters that start their turn at or after the round the
// zone's time is out, and returns the zones that are left.
func (s *Service) endZonesOutOfTime(ctx context.Context, c *combatTx, zs []*zone, ids []string, round int32) ([]*zone, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	var left []*zone
	for _, z := range zs {
		if z.row.EndsRound == nil || round < *z.row.EndsRound || !slices.Contains(ids, z.row.OwnerID) {
			left = append(left, z)
			continue
		}
		if err := c.q.DeleteSpellZone(ctx, z.row.ID); err != nil {
			return nil, fmt.Errorf("end the spell zone: %w", err)
		}
		c.zoneChanged(z)
		if err := s.closeZoneWindows(ctx, c, z.row.ID, endDuration); err != nil {
			return nil, err
		}
		c.queueZone(eventLastingEnded, zoneEvent(z, round, ownerHidden(cs, z), "ended", endDuration))
	}
	return left, nil
}

// driftZones moves the zones that drift, owned by a combatant that starts its turn: they go on away from
// it by a fixed distance, as far as the walls let them.
func (s *Service) driftZones(ctx context.Context, c *combatTx, zs []*zone, ids []string, mark string, round int32) error {
	var drifting []*zone
	for _, id := range ids {
		for _, z := range owned(zs, id) {
			if z.def.movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_DRIFTS {
				drifting = append(drifting, z)
			}
		}
	}
	if len(drifting) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	terrain, err := s.terrainOf(ctx, c.tx, c.session.CampaignID, c.enc)
	if err != nil {
		return fmt.Errorf("read the terrain: %w", err)
	}
	for _, z := range drifting {
		if err := s.drift(ctx, c, z, cs, terrain, mark, round); err != nil {
			return err
		}
	}
	return nil
}

// drift moves one zone away from its caster by the drift distance, as far as the walls let it.
func (s *Service) drift(ctx context.Context, c *combatTx, z *zone, cs []playdb.Combatant, terrain grid.Terrain, mark string, round int32) error {
	owner, ok := combatantByID(cs, z.row.OwnerID)
	if !ok || !placed(owner) {
		return nil
	}
	to := space.Push(terrain, grid.OccupantMap{}, grid.Mover{Flier: true}, grid.Space{At: squareOfCombatant(owner)}, z.origin(), driftFt).To
	if to == z.origin() {
		return nil
	}
	if err := s.relocate(ctx, c, z, terrain, grid.Space{At: to}, mark, round); err != nil {
		return err
	}
	c.queueZone(eventZoneMoved, zoneEvent(z, round, owner.Hidden, "zone_moved", ""))
	return nil
}

// catchWhoStarts catches each creature that starts its turn in a zone.
func (s *Service) catchWhoStarts(ctx context.Context, c *combatTx, zs []*zone, ids []string, mark string, round int32) error {
	for _, id := range ids {
		for _, z := range zs {
			cs, err := listCombatants(ctx, c)
			if err != nil {
				return err
			}
			who, ok := combatantByID(cs, id)
			if !ok || !z.holds(boardOf(c.enc), cs, who) {
				continue
			}
			if err := s.catchZone(ctx, c, cs, zoneCatch{z: z, who: who, why: zoneWhyStart, mark: mark, round: round}); err != nil {
				return err
			}
		}
	}
	return nil
}

// zoneEvent is the event of a zone that ended or moved: the caster, hidden from a player who does not
// see it.
func zoneEvent(z *zone, round int32, hidden bool, change, reason string) actionEvent {
	return actionEvent{
		Round: round, Secret: hidden, Actor: z.row.OwnerID, Key: z.row.SpellKey,
		Lasting: &lastingEvent{Key: z.row.SpellKey, Change: change, Targets: []string{z.row.OwnerID}, Caster: z.row.OwnerID, Reason: reason},
	}
}

// ownerHidden says the caster of the zone is a combatant the players do not see.
func ownerHidden(cs []playdb.Combatant, z *zone) bool {
	o, ok := combatantByID(cs, z.row.OwnerID)
	return !ok || o.Hidden
}

// zonesAfterMove looks at the zones for what a move put on a new square: the mover, and the creature it
// dragged along.
func (s *Service) zonesAfterMove(ctx context.Context, a *moveAttempt) error {
	if !a.squareChanged {
		return nil
	}
	from := squareOfState(a.made.From)
	steps := []zoneStep{{who: a.target.ID, from: from, path: grid.PathSquares(from, a.to, a.req.walking()), travels: a.req.walking()}}
	if a.draggedMoved != nil {
		steps = append(steps, zoneStep{who: a.draggedMoved.ID, from: a.draggedFrom, path: []grid.Square{squareOfCombatant(*a.draggedMoved)}, travels: a.req.walking()})
	}
	return s.zonesAfterSteps(ctx, a.c, steps...)
}
