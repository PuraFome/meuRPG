package play

import (
	"context"
	"errors"
	"fmt"
	"math"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/authz"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/rulewarn"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Moving the area a spell keeps by hand (SRD 5.1, Moonbeam): on each of its turns after
// the cast, the caster may use an action to move the beam up to 60 feet. The creatures the area now
// covers and did not before are caught as if they had come in. The master moves any zone, without the
// action and the distance (a token put right), or acts for the caster (by_caster), who then pays and is held
// to the distance, with the master's warning to go past either. Without a map the caster's move lists who is in the new
// area instead of picking a square.

// MoveSpellZone implements playv1connect.CombatServiceHandler.
func (s *Service) MoveSpellZone(
	ctx context.Context,
	req *connect.Request[playv1.MoveSpellZoneRequest],
) (*connect.Response[playv1.MoveSpellZoneResponse], error) {
	if err := refuseConfirmed(ctx, req.Msg); err != nil {
		return nil, err
	}
	m, key, encID, err := memberCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId())
	if err != nil {
		return nil, err
	}
	zoneID, err := parseCombatID(req.Msg.GetZoneId(), "zone")
	if err != nil {
		return nil, err
	}
	var moved zoneMoved
	res, err := s.write(ctx, combatWrite{m: m, key: key, hash: idem.Hash(req.Msg), kind: eventZoneMoved, encounterID: encID}, func(c *combatTx) (any, error) {
		moved = zoneMoved{}
		return s.moveZoneIn(ctx, c, m, zoneMoveAsk{zoneID: zoneID, origin: req.Msg.GetOrigin(), listed: req.Msg.GetCombatantIds(), byCaster: req.Msg.GetByCaster(), confirmed: req.Msg.GetConfirmedRules()}, &moved)
	})
	if err != nil {
		return nil, s.dbError(ctx, "move a spell zone", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishZoneMoved(ctx, m.CampaignID, d.enc, moved.ownerHidden)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.MoveSpellZoneResponse{Encounter: out}), nil
}

// PreviewSpellZoneMove implements playv1connect.CombatServiceHandler. Not built yet.
func (s *Service) PreviewSpellZoneMove(
	ctx context.Context,
	req *connect.Request[playv1.PreviewSpellZoneMoveRequest],
) (*connect.Response[playv1.PreviewSpellZoneMoveResponse], error) {
	if _, err := authz.RequireCampaignMember(ctx, req.Msg.GetCampaignId()); err != nil {
		return nil, err
	}
	return nil, connect.NewError(connect.CodeUnimplemented, errors.New("the preview of a zone's move is not built yet"))
}

// zoneMoved is what the transaction of MoveSpellZone leaves for the streams.
type zoneMoved struct{ ownerHidden bool }

// zoneMoveAsk is what a MoveSpellZone request asks.
type zoneMoveAsk struct {
	zoneID string
	// origin is the new point on a map and listed who is in the new area without one; to is the square read from origin.
	origin    *playv1.SpellOrigin
	listed    []string
	to        grid.Square
	byCaster  bool
	confirmed []playv1.MasterRule
}

// moveZoneIn is the transaction of MoveSpellZone: the checks, the cost, the new place, what the area
// reaches there and what its undo puts back.
func (s *Service) moveZoneIn(ctx context.Context, c *combatTx, m authz.Membership, ask zoneMoveAsk, out *zoneMoved) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	// A player's move is always the caster's; the master's is when they act for the caster.
	forCaster := !c.by.mayGoPast() || ask.byCaster
	z, owner, err := s.zoneToMove(ctx, c, m, ask.zoneID, forCaster)
	if err != nil {
		return nil, err
	}
	out.ownerHidden = owner.Hidden
	move := s.moveOnMap
	if isTheatre(c.enc) {
		move = s.moveListed
	}
	ev, err := move(ctx, c, m, z, owner, ask, forCaster)
	if err != nil {
		return nil, err
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	c.characterID = &owner.CharacterID
	return ev, nil
}

// moveOnMap moves the area to the square picked.
func (s *Service) moveOnMap(ctx context.Context, c *combatTx, m authz.Membership, z *zone, owner playdb.Combatant, ask zoneMoveAsk, forCaster bool) (actionEvent, error) {
	if ask.origin == nil || len(ask.listed) > 0 {
		return actionEvent{}, connect.NewError(connect.CodeInvalidArgument, errors.New("on a map, a move takes the origin and no combatant_ids"))
	}
	ask.to = grid.Square{Col: int(ask.origin.GetCol()), Row: int(ask.origin.GetRow())}
	terrain, err := s.terrainOf(ctx, c.tx, m.CampaignID, c.enc)
	if err != nil {
		return actionEvent{}, fmt.Errorf("read the terrain: %w", err)
	}
	if !terrain.Grid.Contains(ask.to) || terrain.Walls.Has(ask.to) {
		return actionEvent{}, connect.NewError(connect.CodeInvalidArgument, errors.New("origin must be a free square of the map"))
	}
	if forCaster {
		if err := s.mayMoveByHand(ctx, c, z, owner, ask); err != nil {
			return actionEvent{}, err
		}
	}
	return s.moveAndKeep(ctx, c, z, owner, terrain, ask.to, forCaster)
}

// moveListed is the caster's move without a map: the new list replaces the old, and there is no distance to measure. The
// caller lists the creatures they see; the master acting for a player's character, the ones that player sees.
func (s *Service) moveListed(ctx context.Context, c *combatTx, m authz.Membership, z *zone, owner playdb.Combatant, ask zoneMoveAsk, forCaster bool) (actionEvent, error) {
	listed := zonedef.Members{}
	for _, id := range ask.listed {
		listed = append(listed, zonedef.Member{ID: id})
	}
	switch {
	case ask.origin != nil:
		return actionEvent{}, connect.NewError(connect.CodeInvalidArgument, errors.New("a combat without a map has no origin: list who is in the area"))
	case !forCaster:
		return actionEvent{}, connect.NewError(connect.CodeInvalidArgument, errors.New("without a map the master sets who is in the area (SetSpellZoneMembers), or moves by_caster"))
	case !listed.WellFormed():
		return actionEvent{}, errZoneList()
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return actionEvent{}, err
	}
	sees := c.actorSight(c.viewer(m, cs), cs, owner)
	for _, id := range ask.listed {
		if _, err := findCombatant(cs, id, sees); err != nil {
			return actionEvent{}, err
		}
	}
	after, err := z.resolved(cs, owner, listed)
	if err != nil {
		return actionEvent{}, err
	}
	ask.to = z.origin() // no distance is past the range
	if err := s.mayMoveByHand(ctx, c, z, owner, ask); err != nil {
		return actionEvent{}, err
	}
	before, err := shootZoneMove(ctx, c, z)
	if err != nil {
		return actionEvent{}, err
	}
	if err := z.payMove(ctx, c, owner); err != nil {
		return actionEvent{}, err
	}
	if _, err := s.relist(ctx, c, z, after); err != nil {
		return actionEvent{}, err
	}
	ev := zoneEvent(z, c.enc.Round, owner.Hidden, "zone_moved", "")
	ev.ZoneMove, err = before.changes(ctx, c)
	return ev, err
}

// moveAndKeep spends what the move costs the caster, puts the area on its new square and returns the move's event with
// what its undo puts back.
func (s *Service) moveAndKeep(ctx context.Context, c *combatTx, z *zone, owner playdb.Combatant, terrain grid.Terrain, to grid.Square, forCaster bool) (actionEvent, error) {
	before, err := shootZoneMove(ctx, c, z)
	if err != nil {
		return actionEvent{}, err
	}
	if forCaster {
		if err := z.payMove(ctx, c, owner); err != nil {
			return actionEvent{}, err
		}
	}
	if err := s.relocate(ctx, c, z, terrain, to, currentMark(c), c.enc.Round); err != nil {
		return actionEvent{}, err
	}
	ev := zoneEvent(z, c.enc.Round, owner.Hidden, "zone_moved", "")
	ev.ZoneMove, err = before.changes(ctx, c)
	return ev, err
}

// zoneToMove finds the zone the caller may move and its caster: a zone the caller does not read is not
// found, one they read and cannot move is refused, and so is a zone that stays where it is.
func (s *Service) zoneToMove(ctx context.Context, c *combatTx, m authz.Membership, zoneID string, forCaster bool) (*zone, playdb.Combatant, error) {
	notFound := connect.NewError(connect.CodeNotFound, errors.New("zone not found"))
	if c.enc.Status != statusActive {
		return nil, playdb.Combatant{}, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE, "the combat is not running")
	}
	row, err := c.q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: zoneID, EncounterID: c.enc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, playdb.Combatant{}, notFound
	}
	if err != nil {
		return nil, playdb.Combatant{}, fmt.Errorf("find the spell zone: %w", err)
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, playdb.Combatant{}, err
	}
	z, ok := readZone(row)
	owner, found := combatantByID(cs, row.OwnerID)
	if !ok || !found || !c.viewer(m, cs).sees(owner) {
		return nil, playdb.Combatant{}, notFound
	}
	if err := c.viewer(m, cs).mayAct(owner); err != nil {
		return nil, playdb.Combatant{}, err
	}
	if z.def.Kind == zonedef.Wall {
		return nil, playdb.Combatant{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("a wall is not moved: end it and cast the spell again"))
	}
	if z.def.NearFt > 0 { // Flaming Sphere keeps its square
		return nil, playdb.Combatant{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("this area is not moved yet: end it and cast the spell again"))
	}
	if z.def.MoveRangeFt == 0 && forCaster {
		return nil, playdb.Combatant{}, connect.NewError(connect.CodeInvalidArgument, errors.New("this zone is not moved by an action"))
	}
	return z, owner, nil
}

// moveCost says whether the caster already spent what a move of the zone costs, and the reason that refuses it.
func (z *zone) moveCost(owner playdb.Combatant) (bool, playv1.EncounterBlockedReason) {
	if z.def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_BONUS_ACTION {
		return owner.BonusActionUsed, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_BONUS_ACTION_USED
	}
	return owner.ActionUsed, playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ACTION_USED
}

// mayMoveByHand checks what a move for the caster needs: the caster's turn, its cost still free and a square within the
// distance. The master goes past a spent cost or the distance by confirming the warning; a player goes past neither.
func (s *Service) mayMoveByHand(ctx context.Context, c *combatTx, z *zone, owner playdb.Combatant, ask zoneMoveAsk) error {
	if err := s.mustActNow(ctx, c, owner); err != nil {
		return err
	}
	if used, reason := z.moveCost(owner); used {
		if err := c.takeEconomy(c.by, owner.ID, errEncounter(reason, "what moving the area costs is used this turn")); err != nil {
			return err
		}
	}
	if past := zonemove.PastRange(z.def.MoveRangeFt, z.origin(), ask.to); past > 0 {
		missing := clamp32(past, 0, math.MaxInt32)
		far := rulewarn.Break{Rule: playv1.MasterRule_MASTER_RULE_SPELL_RANGE, Breaker: owner.ID, MissingFt: missing}
		refusal := errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH,
			fmt.Sprintf("the area moves up to %d feet", z.def.MoveRangeFt), func(b *playv1.EncounterBlocked) { b.MissingFt = missing })
		if err := c.warn.Take(c.by.mayGoPast(), far, refusal); err != nil {
			return err
		}
	}
	return c.settleRules(ctx, owner.ID, ask.confirmed)
}

// payMove spends what a move of the zone costs. One the master confirmed past a spent cost stays spent.
func (z *zone) payMove(ctx context.Context, c *combatTx, owner playdb.Combatant) error {
	action, bonus := owner.ActionUsed, owner.BonusActionUsed
	if z.def.Movement == playv1.SpellZoneMovement_SPELL_ZONE_MOVEMENT_BONUS_ACTION {
		bonus = true
	} else {
		action = true
	}
	if err := c.q.SetCombatantEconomy(ctx, playdb.SetCombatantEconomyParams{
		ID: owner.ID, ActionUsed: action, BonusActionUsed: bonus, ReactionUsed: owner.ReactionUsed, Dashed: owner.Dashed,
	}); err != nil {
		return fmt.Errorf("spend what the move costs: %w", err)
	}
	return nil
}

// publishZoneMoved tells the streams a zone moved: everyone when its caster is seen, only the master
// when the caster is hidden (a hint to the players would say that something happened).
func (s *Service) publishZoneMoved(ctx context.Context, campaignID string, enc playdb.Encounter, ownerHidden bool) {
	if ownerHidden {
		s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{Master: true}, Message: encounterChangedMessage(enc)})
		s.publishLogChanged(ctx, campaignID, enc.ID, false)
		return
	}
	s.publishEncounterChanged(ctx, campaignID, enc)
	s.publishLogChanged(ctx, campaignID, enc.ID, true)
}
