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
	"github.com/PuraFome/meuRPG/backend/internal/play/moving"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Where the zones are looked at: when a creature changes square (a walk, a jump, a push, a shove, the
// master's forced move, a placement), when a turn starts, and when the area itself moves (the caster
// walks with Spirit Guardians, Moonbeam is moved, Cloudkill drifts). A creature that comes into an
// area it was not in, or begins its turn inside, is caught (zones_trigger.go). The lines the catches
// write are held until the change's own event is written, so the log reads the move, then what it
// brought.

// zoneStep is a creature that changed square (moving.Step).
type zoneStep = moving.Step

// currentMark is the turn that runs: the round and the current combatant (setCurrent renames the marks).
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
	ground, err := s.groundFor(ctx, c, cs...)
	if err != nil {
		return err
	}
	for _, st := range withRiders(cs, steps) {
		who, _ := combatantByID(cs, st.Who) // one that is gone reads as one square
		st.Space, st.Ground = spreadOf(cs, who, true), ground
		if err := s.followCaster(ctx, c, zs, st.Who, mark, c.enc.Round, followMoved); err != nil {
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

// stopAtWebs adds the areas that let go (Web) a walk would cross: the mover starts and would end outside, and the area
// would ask it or its rider now. The walk ends on the first square of one, where zonesAfterMove asks the save.
func (s *Service) stopAtWebs(ctx context.Context, a *moveAttempt) error {
	zs, err := listZones(ctx, a.c)
	if err != nil || !placed(a.target) || a.c.enc.Status != statusActive {
		return err
	}
	end, mark := spaceOf(a.cs, a.target).MoveTo(a.to), currentMark(a.c)
	for _, z := range zs {
		owner, ok := combatantByID(a.cs, z.row.OwnerID)
		if !ok || !z.def.LetsGo || !z.asks(zoneWhyEnter) || z.inside(a.cs, a.target) || end.Any(z.has) {
			continue
		}
		rider := riderOf(a.cs, a.target.ID)
		if z.catches(owner, a.target, mark) || rider != nil && z.catches(owner, *rider, mark) {
			a.th.webs = append(a.th.webs, z.squares...)
		}
	}
	return nil
}

// releaseLeavers ends what the areas that let go (zonedef.Def.LetsGo) have on each creature a change left outside them:
// the effects, a line for each, and the saves it waits on (one with no result was not asked on the turn). It runs where every
// change settles (settleRest), by whatever road, and, ahead of their own event, in a replayed action (writeAmbient) and a
// move that springs a trap (fireAll). The undo of the change opens again the questions that change did not ask itself.
func (s *Service) releaseLeavers(ctx context.Context, c *combatTx) error {
	if c.enc.ID == "" { // a change of vitals with no combat
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	for _, z := range slices.DeleteFunc(zs, func(z *zone) bool { return !z.def.LetsGo }) {
		if err := s.releaseFrom(ctx, c, z); err != nil {
			return err
		}
	}
	return nil
}

// releaseFrom is releaseLeavers for one area.
func (s *Service) releaseFrom(ctx context.Context, c *combatTx, z *zone) error {
	cs, rows, err := listWithEffects(ctx, c)
	if err != nil {
		return err
	}
	before := len(c.reactionNotes)
	out := slices.DeleteFunc(slices.Clone(cs), func(who playdb.Combatant) bool { return z.inside(cs, who) })
	held := slices.DeleteFunc(rows, func(st playdb.CombatantState) bool {
		return conv.OrZero(st.GroupID) != z.row.CastID || !slices.ContainsFunc(out, func(o playdb.Combatant) bool { return o.ID == st.CombatantID })
	})
	if len(held) > 0 { // only an end is worth the two reads that say who is told of it
		read, _, err := s.diffReaders(ctx, c, "", func() error { return s.endEffectRows(ctx, c, cs, held, endLeftArea) })
		if err != nil {
			return err
		}
		c.released.add(read)
	}
	if err := s.closeZoneSaves(ctx, c, endLeftArea, func(t windowTrigger) bool {
		return t.Zone == z.row.ID && slices.ContainsFunc(out, func(o playdb.Combatant) bool { return o.ID == t.Target })
	}); err != nil {
		return err
	}
	for _, n := range c.reactionNotes[before:] {
		if err := z.markHit(ctx, c, windowTriggerOf(n.window).Target, ""); err != nil {
			return err
		}
		if !c.openedNow(n.window.ID) {
			c.leftWindows = append(c.leftWindows, n.window.ID)
		}
	}
	return nil
}

// withRiders adds to the steps the rider of each creature that stepped: it went along on its mount's square, so it entered what the
// mount did (combat_mount.go, carryRider). A creature that has a step of its own keeps it.
func withRiders(cs []playdb.Combatant, steps []zoneStep) []zoneStep {
	out := slices.Clone(steps)
	for _, st := range steps {
		rider := riderOf(cs, st.Who)
		if rider == nil || slices.ContainsFunc(steps, func(o zoneStep) bool { return o.Who == rider.ID }) {
			continue
		}
		along := st
		along.Who = rider.ID
		out = append(out, along)
	}
	return out
}

// zoneAfterStep catches the creature that stepped when the step brought it into the zone.
// Spike Growth hurts it for the squares it crossed instead. A creature that comes down enters an area that lies on the
// ground where it lands (moving.Step.Lands); an area that fills the air held it already.
func (s *Service) zoneAfterStep(ctx context.Context, c *combatTx, z *zone, st zoneStep, mark string) error {
	if !z.def.OnGround() {
		st.Lands = nil
	}
	if z.def.Kind == zonedef.Spikes {
		return s.spikeCatch(ctx, c, z, st)
	}
	if !st.Enters(z.has) {
		return nil
	}
	return s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnter, mark: mark, round: c.enc.Round}, st.Who)
}

// catchByID catches the creature with the id, as it stands now. An area that lets go catches only who is in it then: a
// move that only crossed it brings nothing.
func (s *Service) catchByID(ctx context.Context, c *combatTx, k zoneCatch, id string) error {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	who, ok := combatantByID(cs, id)
	if !ok || k.z.def.LetsGo && !k.z.inside(cs, who) {
		return nil
	}
	k.who = who
	return s.catchZone(ctx, c, cs, k)
}

// zoneSquares are the squares a zone keeps when it spreads from every square of the space, after the walls cut it: for
// an area that asks who is near it, the near ones of its one square of origin.
func zoneSquares(z *zone, terrain grid.Terrain, from grid.Space) []grid.Square {
	if z.def.NearFt > 0 {
		return z.def.NearSquares(terrain, from.At)
	}
	return terrain.OpenAround(grid.Area{Shape: z.def.Shape, SizeFt: z.sizeFt()}, from, z.def.Corners)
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
		if z.def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_FOLLOWS_CASTER {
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
			c.areaTouched = true
			err = s.relocate(ctx, c, z, terrain, from, mark, round)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// relayZones lays again the zones that follow a combatant, or its rider, when the side of its space is no longer what it
// was in before, the combatant ahead of the change (zero: none).
func (s *Service) relayZones(ctx context.Context, c *combatTx, before playdb.Combatant, why follow) error {
	if before.ID == "" || isTheatre(c.enc) || c.enc.Status != statusActive {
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
	now, ok := combatantByID(cs, before.ID)
	if !ok || !placed(now) || spaceOf(cs, now).Side == spaceOf(cs, before).Side {
		return nil
	}
	ids := []string{now.ID}
	if rider := riderOf(cs, now.ID); rider != nil {
		ids = append(ids, rider.ID)
	}
	for _, id := range ids {
		if err := s.followCaster(ctx, c, zs, id, currentMark(c), c.enc.Round, why); err != nil {
			return err
		}
	}
	return nil
}

// reshape gives a combatant the numbers of the form it took or left and lays its zones again.
func (s *Service) reshape(ctx context.Context, c *combatTx, who playdb.Combatant, body link.Character, why follow) error {
	if err := applyBody(ctx, c, who, body, true); err != nil {
		return err
	}
	return s.relayZones(ctx, c, who, why)
}

// relayZonesOfCharacter is relayZones, with nobody caught, where a form ended with only the vitals at hand.
func (s *Service) relayZonesOfCharacter(ctx context.Context, q *playdb.Queries, tx pgx.Tx, campaignID string, enc playdb.Encounter, was playdb.Combatant) error {
	c, err := s.openTx(ctx, combatTx{q: q, tx: tx, session: playdb.GameSession{ID: enc.GameSessionID, CampaignID: campaignID}, enc: enc})
	if err != nil {
		return err
	}
	return s.relayZones(ctx, c, was, followResize)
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
	caught := 0
	for _, who := range cs {
		if !placed(who) || spaceOf(cs, who).Any(was) || !z.inside(cs, who) {
			continue
		}
		if gone, err := z.goneAfter(ctx, c, caught); err != nil || gone {
			return err
		}
		caught++
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnter, mark: mark, round: round}, who.ID); err != nil {
			return err
		}
	}
	return nil
}

// goneAfter says whether the zone ended with one of the catches this change has made of it: a catch may take the caster's
// hit points, and the concentration with them. An ended zone catches nobody else.
func (z *zone) goneAfter(ctx context.Context, c *combatTx, catches int) (bool, error) {
	if catches == 0 {
		return false, nil
	}
	_, err := c.q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: z.row.ID, EncounterID: c.enc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("find the spell zone: %w", err)
	}
	return false, nil
}

// zonesAtTurnStart is what the start of the turn of ids does to the zones: the ones whose time is out
// end, the ones that drift move, and each creature that starts its turn in a zone is caught.
func (s *Service) zonesAtTurnStart(ctx context.Context, c *combatTx, ids []string, round int32) error {
	if len(ids) == 0 {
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

// endsOn says whether a creature that ends its turn on the space is caught by the zone on a map: a square of it is inside
// the zone or near it, or for a wall also within 10 feet of its damaging side.
func (z *zone) endsOn(s grid.Space) bool {
	if z.def.Kind == zonedef.Wall {
		return s.Any(z.hurtsAtEnd)
	}
	return s.Any(z.has) || z.def.NearFt > 0 && s.Any(func(sq grid.Square) bool { return z.reach[sq] })
}

// catchesAtEnd is endsOn of the creature as it stands: without a map, the two lists say it. cs are for a rider's mount.
func (z *zone) catchesAtEnd(cs []playdb.Combatant, who playdb.Combatant) bool {
	if z.members != nil {
		return z.inside(cs, who) || z.near(cs, who)
	}
	return placed(who) && z.endsOn(spaceOf(cs, who))
}

// zonesAtTurnEnd is what the end of a creature's part of the turn does to the zones.
// Each zone that asks for the creatures that end their turn inside (Grease, Wall of Fire) opens its saving throw or its damage.
func (s *Service) zonesAtTurnEnd(ctx context.Context, c *combatTx, who playdb.Combatant, round int32) error {
	if c.enc.Status != statusActive {
		return nil
	}
	zs, err := listZones(ctx, c)
	if err != nil {
		return err
	}
	zs = slices.DeleteFunc(zs, func(z *zone) bool { return !z.def.OnTurnEnd })
	cs, err := mountsOf(ctx, c.q, c.enc.ID, who, zs)
	if err != nil {
		return err
	}
	mark := turnMark(round, conv.OrZero(c.enc.CurrentCombatantID)) + ":end"
	for _, z := range zs {
		if !z.def.OnTurnEnd || !z.catchesAtEnd(cs, who) {
			continue
		}
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnd, mark: mark, round: round}, who.ID); err != nil {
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
		c.endedZones = append(c.endedZones, z.row.ID) // kept, marked, for the undo of the end of the turn
		if err := c.q.EndSpellZone(ctx, playdb.EndSpellZoneParams{ID: z.row.ID, EndedAt: &c.now}); err != nil {
			return nil, fmt.Errorf("end the spell zone: %w", err)
		}
		c.zoneChanged(z)
		if err := s.closeZoneWindows(ctx, c, z.row.ID, endDuration); err != nil {
			return nil, err
		}
		// Written now: a queued line comes after what the undo of the end keeps.
		if _, err := insertEventID(ctx, c, eventLastingEnded, &c.actorUserID, nil, zoneEvent(z, round, ownerHidden(cs, z), "ended", endDuration)); err != nil {
			return nil, err
		}
	}
	return left, nil
}

// driftZones moves the zones that drift, owned by a combatant that starts its turn: they go on away from
// it by a fixed distance, as far as the walls let them.
func (s *Service) driftZones(ctx context.Context, c *combatTx, zs []*zone, ids []string, mark string, round int32) error {
	var drifting []*zone
	for _, id := range ids {
		for _, z := range owned(zs, id) {
			if z.members == nil && z.def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_DRIFTS { // no drift without a map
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
	to := moving.PlanPush(terrain, grid.OccupantMap{}, grid.Mover{Flier: true}, grid.Space{At: squareOfCombatant(owner)}, z.origin(), zonedef.DriftFt, false).To
	if to == z.origin() {
		return nil
	}
	if err := s.relocate(ctx, c, z, terrain, grid.Space{At: to}, mark, round); err != nil {
		return err
	}
	// Written now: a queued line comes after what the undo of the end keeps.
	_, err := insertEventID(ctx, c, eventZoneMoved, &c.actorUserID, nil, zoneEvent(z, round, owner.Hidden, "zone_moved", ""))
	return err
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

// zonesAfterMove looks at the zones for what a move put on a new square, or down on the ground: the mover, and the
// creature it dragged along.
func (s *Service) zonesAfterMove(ctx context.Context, a *moveAttempt) error {
	comesDown := a.wasAir && !a.target.Airborne
	if !a.squareChanged && !comesDown {
		return nil
	}
	from := squareOfState(a.made.From)
	steps := []zoneStep{{Who: a.target.ID, From: from, Path: moving.PathOf(from, a.to, a.req.walking()), Travels: a.req.walking()}}
	if comesDown {
		// A walk or a jump comes down where it starts; a forced move or a placement, where it puts the creature.
		at := a.to
		if from != nil && (a.req.walking() || a.req.jump != playv1.JumpKind_JUMP_KIND_UNSPECIFIED) {
			at = *from
		}
		steps[0].Lands = &at
	}
	if a.draggedMoved != nil {
		steps = append(steps, zoneStep{Who: a.draggedMoved.ID, From: a.draggedFrom, Path: []grid.Square{squareOfCombatant(*a.draggedMoved)}, Travels: a.req.walking()})
	}
	return s.zonesAfterSteps(ctx, a.c, steps...)
}
