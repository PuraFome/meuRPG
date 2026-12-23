package play

import (
	"context"
	"errors"
	"fmt"
	"math"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/landing"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// A teleport spell on a map (SRD 5.1, Misty Step): the cast puts the caster on the square it was given, with no
// movement spent, no opportunity attack and no cover mark. Without a square the master moves the token.

// teleportEvent is where a teleport put the caster and where it stood.
type teleportEvent struct {
	From *moveState `json:"from,omitempty"`
	Col  int32      `json:"col,omitempty"`
	Row  int32      `json:"row,omitempty"`
}

// checkTeleport checks the square a teleport spell was given, before anything is spent.
func (f *castFlow) checkTeleport(context.Context) error {
	dest := f.req.GetDestination()
	_, teleports := landing.ReachFt[f.call.spellKey]
	if dest == nil {
		return f.requireDestination(teleports)
	}
	switch {
	case !teleports:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("destination is for a teleport spell"))
	case f.c.replay == nil && f.caster.MountedOnID != nil && unseenMountOf(f.cs, f.v, f.caster) == nil:
		return mountedError(f.caster.ID) // a rider does not teleport alone: it gets off first
	case isTheatre(f.c.enc):
		return connect.NewError(connect.CodeInvalidArgument, errors.New("this combat has no map: there is no square to teleport to"))
	case !inGrid(f.c.enc, dest.GetCol(), dest.GetRow()):
		return connect.NewError(connect.CodeInvalidArgument, errors.New("destination must be a square of the grid"))
	case !placed(f.caster):
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_PLACED, "the caster is not on the map yet")
	}
	to := grid.Square{Col: int(dest.GetCol()), Row: int(dest.GetRow())}
	if err := f.squareFree(to); err != nil || f.Failed {
		return err
	}
	f.landing = &to
	return nil
}

// requireDestination refuses a player's cast of a teleport spell on a map that came without a square: only the
// master may leave it out (and then moves the token himself).
func (f *castFlow) requireDestination(teleports bool) error {
	if !teleports || f.v.master || isTheatre(f.c.enc) {
		return nil
	}
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_DESTINATION_REQUIRED, "pick the square to teleport to")
}

// squareFree judges the square by the one rule of play/landing: an error refuses the cast before anything is
// spent; a cast that fails is noted in f.Miss.
func (f *castFlow) squareFree(to grid.Square) error {
	facts := landing.Facts{
		Master: f.v.master, Accepted: f.c.replay != nil, Mounted: ridingOn(f.cs, f.caster) != nil,
		Far:    grid.RangeFt(squareOfCombatant(f.caster), to) > landing.ReachFt[f.call.spellKey],
		Unseen: f.v.sight != nil && !f.v.sight.sight.Sees(f.v.userID, to),
		Wall:   f.terrain.Walls.Has(to), KnownWall: planOn(f.v, f.terrain, f.known).Walls.Has(to),
	}
	for _, o := range f.cs { // a hidden creature stands there too
		if o.ID != f.caster.ID && !samePair(o, f.caster) && !o.Defeated && placed(o) && squareOfCombatant(o) == to {
			facts.Taken, facts.SeenTaken = true, facts.SeenTaken || f.v.sees(o)
		}
	}
	refused, why := landing.Judge(facts)
	switch {
	case !refused:
		f.Miss = landing.MissOf(why)
		return nil
	case why == landing.Far:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TELEPORT_TOO_FAR, "that square is farther than the spell reaches")
	case why == landing.Wall:
		return errWall()
	case why == landing.Creature:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_SQUARE_OCCUPIED, "another combatant is on that square")
	}
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_DESTINATION_UNAVAILABLE, "that square is not available")
}

// teleport puts the caster on the square the cast chose.
func (f *castFlow) teleport(ctx context.Context) error {
	if f.landing == nil {
		return nil
	}
	col, row := clamp32(f.landing.Col, 0, math.MaxInt32), clamp32(f.landing.Row, 0, math.MaxInt32)
	if err := f.c.q.SetCombatantPlace(ctx, playdb.SetCombatantPlaceParams{ID: f.caster.ID, GridCol: &col, GridRow: &row, CoverMark: "none"}); err != nil {
		return fmt.Errorf("teleport the caster: %w", err)
	}
	if err := carryRider(ctx, f.c.q, f.caster.ID); err != nil {
		return err
	}
	f.out.made.Teleport = &teleportEvent{From: moveStateIn(f.cs, f.caster), Col: col, Row: row}
	moved := f.caster
	moved.GridCol, moved.GridRow, moved.CoverMark = &col, &row, "none"
	f.landed = &moved
	from := squareOfCombatant(f.caster)
	// The landing comes into the areas spells keep on the map as a step does (zones_hooks.go).
	return f.s.zonesAfterSteps(ctx, f.c, zoneStep{who: f.caster.ID, from: &from, path: []grid.Square{*f.landing}})
}

// fireTrapOnLanding fires the trap on the square the caster landed on, as a move into it does: the cast's own
// event is written now and the firing is the change's own (so a retry finds it under the idempotency key and an
// undo takes the firing back first, then the cast). The answer is still the cast's: the firing carries its fields.
func (f *castFlow) fireTrapOnLanding(ctx context.Context, made actionEvent) (any, error) {
	if f.landed == nil {
		return made, nil
	}
	th, err := f.s.newTrapHook(ctx, f.c.tx, f.m.CampaignID, f.c.enc, f.caster)
	if err != nil {
		return nil, err
	}
	th.landed(*f.landing)
	ev, err := th.fire(ctx, f.c, f.cs, *f.landed)
	if err != nil || ev == nil {
		return made, err
	}
	if err := insertEvent(ctx, f.c, eventSpellCast, &f.c.actorUserID, nil, made); err != nil {
		return nil, err
	}
	th.fired = ev
	f.out.hook = th
	f.c.kind = eventTrapTriggered
	f.out.made.Trap = ev
	return f.out.made, nil
}

// castTeleportBack puts the caster back where it stood before a teleport.
func (u *undoer) castTeleportBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if ev.Teleport == nil || ev.Teleport.From == nil {
		return nil
	}
	from := ev.Teleport.From
	var col, row *int32
	if from.Placed {
		col, row = &from.Col, &from.Row
	}
	if err := u.c.q.SetCombatantPlace(ctx, playdb.SetCombatantPlaceParams{ID: who.ID, GridCol: col, GridRow: row, CoverMark: coverOrNone(from.Cover)}); err != nil {
		return fmt.Errorf("put back the teleport: %w", err)
	}
	return carryRiderBack(ctx, u.c.q, who.ID, from)
}

// publishTeleport tells the streams and the fog that the caster landed, after the commit.
func (s *Service) publishTeleport(ctx context.Context, campaignID string, d *encounterData, ev actionEvent) {
	if ev.Teleport == nil {
		return
	}
	moved, ok := combatantByID(d.cs, ev.Actor)
	if !ok {
		return
	}
	s.publishCombatantMoved(ctx, campaignID, d.enc, moved, squareOfState(ev.Teleport.From))
	if from := ev.Teleport.From; from != nil && from.Cover != "" && from.Cover != "none" { // the mark is on the combatant: who saw it reads again
		s.publishCoverCleared(ctx, campaignID, d.enc, moved)
	}
	s.positionChanged(ctx, campaignID, d.enc, moved, squareOfState(ev.Teleport.From))
	s.publishRideAlong(ctx, campaignID, d, moved, squareOfState(ev.Teleport.From))
	s.noticeAfterMove(ctx, campaignID, d.enc, moved) // a trap near where the caster landed may be noticed, as after a move
}

// unseenMountOf is the mount a rider sits on when the viewer does not see it, or nil: a rider that is not on one, or whose mount the
// viewer sees.
func unseenMountOf(cs []playdb.Combatant, v combatViewer, rider playdb.Combatant) *playdb.Combatant {
	if mount := ridingOn(cs, rider); mount != nil && !v.sees(*mount) {
		return mount
	}
	return nil
}
