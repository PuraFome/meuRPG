package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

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
// area instead of picking a square. Flaming Sphere is rolled by a bonus action in a straight line and hits the creature
// it runs into (play/zonemove); without a map the caller names that creature.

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
		return s.moveZoneIn(ctx, c, m, zoneMoveAsk{zoneID: zoneID, origin: req.Msg.GetOrigin(), listed: req.Msg.GetCombatantIds(), rammed: req.Msg.GetRammedId(), byCaster: req.Msg.GetByCaster(), confirmed: req.Msg.GetConfirmedRules()}, &moved)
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

// PreviewSpellZoneMove implements playv1connect.CombatServiceHandler. It reads the map as the caller knows it, and the
// creatures the area stops for with the eyes of who moves it.
func (s *Service) PreviewSpellZoneMove(
	ctx context.Context,
	req *connect.Request[playv1.PreviewSpellZoneMoveRequest],
) (*connect.Response[playv1.PreviewSpellZoneMoveResponse], error) {
	m, err := authz.RequireCampaignMember(ctx, req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	encID, err := parseCombatID(req.Msg.GetEncounterId(), "encounter")
	if err != nil {
		return nil, err
	}
	zoneID, err := parseCombatID(req.Msg.GetZoneId(), "zone")
	if err != nil {
		return nil, err
	}
	_, d, err := s.readEncounter(ctx, m.CampaignID, encID)
	if err != nil {
		return nil, err
	}
	if err := notEnded(d.enc); err != nil {
		return nil, err
	}
	v, sight, err := s.viewerWith(ctx, m, d.enc, d.cs)
	if err != nil {
		return nil, s.dbError(ctx, "work out what the player sees", err)
	}
	forCaster := !v.mayGoPast() || req.Msg.GetByCaster()
	z, owner, err := zoneToMove(ctx, s.queries, d.enc, d.cs, v, zoneID, forCaster)
	if err != nil {
		return nil, s.dbError(ctx, "find the zone to move", err)
	}
	if isTheatre(d.enc) || req.Msg.GetOrigin() == nil {
		return nil, badArea("the preview of a move takes an origin, on a map")
	}
	shown, err := s.shownTerrain(ctx, m.CampaignID, d.enc, v, sight)
	if err != nil {
		return nil, s.dbError(ctx, "read the terrain the caller knows", err)
	}
	to := squareOfOrigin(req.Msg.GetOrigin())
	if !z.area().Free(shown, shown, to) {
		return nil, errMoveSquare()
	}
	eyes, rangeFt := v, 0
	if forCaster {
		rangeFt = z.def.MoveRangeFt
		if eyes, _, err = s.actorSightFor(ctx, m, d.enc, d.cs, v, sight, owner); err != nil {
			return nil, s.dbError(ctx, "work out what the player sees", err)
		}
	}
	return connect.NewResponse(z.area().Preview(shown, z.origin(), to, standers(d.cs, eyes, v), rangeFt)), nil
}

// shownTerrain is the map of the combat as the caller knows it.
func (s *Service) shownTerrain(ctx context.Context, campaignID string, enc playdb.Encounter, v combatViewer, sight *fogSight) (grid.Terrain, error) {
	terrain, err := s.terrainOf(ctx, nil, campaignID, enc)
	if err != nil {
		return terrain, err
	}
	known, err := sight.knownTerrain(ctx, nil, v)
	return planOn(v, terrain, known), err
}

func (z *zone) area() zonemove.Area { return zonemove.Area{Def: z.def, SizeFt: z.sizeFt()} }

func squareOfOrigin(o *playv1.SpellOrigin) grid.Square {
	return grid.Square{Col: int(o.GetCol()), Row: int(o.GetRow())}
}

func errMoveSquare() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New("origin must be a free square of the map"))
}

// standers are the creatures standing on the map: eyes are of who moves the area and shown of the caller.
func standers(cs []playdb.Combatant, eyes, shown combatViewer) []zonemove.Stander {
	var out []zonemove.Stander
	for _, o := range cs {
		if placed(o) && !o.Defeated {
			out = append(out, zonemove.Stander{ID: o.ID, At: squareOfCombatant(o), Seen: eyes.sees(o), Shown: shown.sees(o)})
		}
	}
	return out
}

// zoneMoved is what the transaction of MoveSpellZone leaves for the streams.
type zoneMoved struct{ ownerHidden bool }

// zoneMoveAsk is what a MoveSpellZone request asks.
type zoneMoveAsk struct {
	zoneID string
	// origin is the new point on a map and listed who is in the new area without one; to is the square read from origin.
	origin    *playv1.SpellOrigin
	listed    []string
	rammed    string // the creature the sphere hits without a map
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
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	z, owner, err := zoneToMove(ctx, c.q, c.enc, cs, c.viewer(m, cs), ask.zoneID, forCaster)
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
	if ask.origin == nil || len(ask.listed) > 0 || ask.rammed != "" {
		return actionEvent{}, connect.NewError(connect.CodeInvalidArgument, errors.New("on a map, a move takes the origin, no combatant_ids and no rammed_id"))
	}
	ask.to = squareOfOrigin(ask.origin)
	terrain, err := s.terrainOf(ctx, c.tx, m.CampaignID, c.enc)
	if err != nil {
		return actionEvent{}, fmt.Errorf("read the terrain: %w", err)
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return actionEvent{}, err
	}
	v := c.viewer(m, cs)
	known, err := c.sight.knownTerrain(ctx, c.tx, v)
	if err != nil {
		return actionEvent{}, err
	}
	if !z.area().Free(terrain, planOn(v, terrain, known), ask.to) {
		return actionEvent{}, errMoveSquare()
	}
	if forCaster {
		if err := s.mayMoveByHand(ctx, c, z, owner, ask); err != nil {
			return actionEvent{}, err
		}
		v = c.actorSight(v, cs, owner)
	}
	roll := z.area().Roll(terrain, z.origin(), ask.to, standers(cs, v, v), !forCaster)
	return s.moveAndKeep(ctx, c, z, owner, terrain, roll, forCaster)
}

// moveListed is the caster's move without a map: the new list replaces the old, and there is no distance to measure. The
// caller lists the creatures they see; the master acting for a player's character, the ones that player sees.
func (s *Service) moveListed(ctx context.Context, c *combatTx, m authz.Membership, z *zone, owner playdb.Combatant, ask zoneMoveAsk, forCaster bool) (actionEvent, error) {
	listed, rammed, err := z.listedBy(ask, forCaster)
	if err != nil {
		return actionEvent{}, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return actionEvent{}, err
	}
	sees := c.actorSight(c.viewer(m, cs), cs, owner)
	for _, id := range slices.Concat(ask.listed, rammed) {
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
	if err := s.ramInto(ctx, c, z, rammed); err != nil {
		return actionEvent{}, err
	}
	ev := zoneEvent(z, c.enc.Round, owner.Hidden, "zone_moved", "")
	ev.ZoneMove, err = before.changes(ctx, c)
	return ev, err
}

// listedBy reads the list a move without a map asks, and the creature the sphere hits, which is near it.
func (z *zone) listedBy(ask zoneMoveAsk, forCaster bool) (listed zonedef.Members, rammed []string, err error) {
	listed = zonedef.Members{}
	for _, id := range ask.listed {
		listed = append(listed, zonedef.Member{ID: id})
	}
	bad := func(msg string) error { return connect.NewError(connect.CodeInvalidArgument, errors.New(msg)) }
	switch {
	case ask.origin != nil:
		err = bad("a combat without a map has no origin: list who is in the area")
	case !forCaster:
		err = bad("without a map the master sets who is in the area (SetSpellZoneMembers), or moves by_caster")
	case !listed.WellFormed():
		err = errZoneList()
	case z.def.NearFt > 0 && len(listed) > 0, z.def.NearFt == 0 && ask.rammed != "":
		err = bad("the sphere takes rammed_id alone, every other area combatant_ids")
	case ask.rammed != "":
		rammed, listed = []string{ask.rammed}, listed.With(ask.rammed, true)
	}
	return listed, rammed, err
}

// moveAndKeep spends what the move costs the caster, puts the area where it stops, hits whom it runs into and returns the
// move's event with what its undo puts back.
func (s *Service) moveAndKeep(ctx context.Context, c *combatTx, z *zone, owner playdb.Combatant, terrain grid.Terrain, roll zonemove.Roll, forCaster bool) (actionEvent, error) {
	before, err := shootZoneMove(ctx, c, z)
	if err != nil {
		return actionEvent{}, err
	}
	if forCaster {
		if err := z.payMove(ctx, c, owner); err != nil {
			return actionEvent{}, err
		}
	}
	if err := s.relocate(ctx, c, z, terrain, roll.Stop, currentMark(c), c.enc.Round); err != nil {
		return actionEvent{}, err
	}
	if err := s.ramInto(ctx, c, z, roll.Rammed); err != nil {
		return actionEvent{}, err
	}
	ev := zoneEvent(z, c.enc.Round, owner.Hidden, "zone_moved", "")
	ev.ZoneMove, err = before.changes(ctx, c)
	return ev, err
}

// ramInto makes the creatures the sphere runs into save at once. The ram has a mark of its own on the turn, so that the
// turn's end still asks, and every ram hits: only the bonus action counts them.
func (s *Service) ramInto(ctx context.Context, c *combatTx, z *zone, ids []string) error {
	for i, id := range ids {
		if gone, err := z.goneAfter(ctx, c, i); err != nil || gone {
			return err
		}
		delete(z.marks, id)
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyRAM, mark: currentMark(c) + ":ram", round: c.enc.Round}, id); err != nil {
			return err
		}
	}
	return nil
}

// zoneToMove finds the zone the caller may move and its caster: a zone the caller does not read is not
// found, one they read and cannot move is refused, and so is a zone that stays where it is.
func zoneToMove(ctx context.Context, q *playdb.Queries, enc playdb.Encounter, cs []playdb.Combatant, v combatViewer, zoneID string, forCaster bool) (*zone, playdb.Combatant, error) {
	notFound := connect.NewError(connect.CodeNotFound, errors.New("zone not found"))
	if enc.Status != statusActive {
		return nil, playdb.Combatant{}, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE, "the combat is not running")
	}
	row, err := q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: zoneID, EncounterID: enc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, playdb.Combatant{}, notFound
	}
	if err != nil {
		return nil, playdb.Combatant{}, fmt.Errorf("find the spell zone: %w", err)
	}
	z, ok := readZone(row)
	owner, found := combatantByID(cs, row.OwnerID)
	if !ok || !found || !v.sees(owner) {
		return nil, playdb.Combatant{}, notFound
	}
	if err := v.mayAct(owner); err != nil {
		return nil, playdb.Combatant{}, err
	}
	if z.def.Kind == zonedef.Wall {
		return nil, playdb.Combatant{}, connect.NewError(connect.CodeFailedPrecondition, errors.New("a wall is not moved: end it and cast the spell again"))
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
