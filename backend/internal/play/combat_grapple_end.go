package play

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// releaseTx is the whole change of ReleaseGrapple: the grappler lets go whenever it likes,
// with no action (SRD 5.1, "Grappling").
func (s *Service) releaseTx(ctx context.Context, c *combatTx, m authz.Membership, grappledID string) (actionEvent, error) {
	if err := notEnded(c.enc); err != nil {
		return actionEvent{}, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return actionEvent{}, err
	}
	v := c.viewer(m, cs)
	grappled, err := findCombatant(cs, grappledID, v)
	if err != nil {
		return actionEvent{}, err
	}
	holds, err := c.q.ListHolds(ctx, c.enc.ID)
	if err != nil {
		return actionEvent{}, fmt.Errorf("list the holds: %w", err)
	}
	hold, ok := holdOn(holdsOf(holds), grappled)
	if !ok {
		return actionEvent{}, errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_GRAPPLED, "the combatant is not grappled")
	}
	grappler, ok := combatantByID(cs, hold.GrapplerID)
	if !ok {
		return actionEvent{}, errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_GRAPPLED, "the combatant is not grappled")
	}
	if err := v.mayAct(grappler); err != nil {
		return actionEvent{}, err
	}
	if err := releaseHold(ctx, c, grappled, hold); err != nil {
		return actionEvent{}, err
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	c.characterID = &grappler.CharacterID
	return actionEvent{
		Round: c.enc.Round, Secret: secretOf(grappler, grappled), Actor: grappler.ID, Target: grappled.ID,
		Contest: &contestrule.Event{Purpose: contestrule.PurposeGrapple, Line: contestrule.LineReleased},
	}, nil
}

// ReleaseGrapple implements playv1connect.ContestServiceHandler.
func (s *Service) ReleaseGrapple(
	ctx context.Context,
	req *connect.Request[playv1.ReleaseGrappleRequest],
) (*connect.Response[playv1.ReleaseGrappleResponse], error) {
	m, key, encID, err := memberCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId())
	if err != nil {
		return nil, err
	}
	grappledID, err := parseCombatID(req.Msg.GetGrappledId(), "combatant")
	if err != nil {
		return nil, err
	}
	var made actionEvent
	res, err := s.write(ctx, combatWrite{m: m, key: key, hash: idem.Hash(req.Msg), kind: eventGrappleReleased, encounterID: encID}, func(c *combatTx) (any, error) {
		made = actionEvent{}
		var err error
		if made, err = s.releaseTx(ctx, c, m, grappledID); err != nil {
			return nil, err
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "release a grapple", err)
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read the release", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChangedFor(ctx, m.CampaignID, d, ev.Actor, ev.Target)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !ev.Secret)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.ReleaseGrappleResponse{Encounter: out}), nil
}

// holdBroken says a hold's creatures are gone from the fight, the grappled one lost the
// condition, or the grappler is defeated or incapacitated (SRD 5.1, Conditions, Grappled).
func holdBroken(by map[string]playdb.Combatant, h playdb.CombatHold) bool {
	grappled, okG := by[h.GrappledID]
	grappler, okR := by[h.GrapplerID]
	return !okG || !okR || !isGrappled(grappled) || grappler.Defeated || grappled.Defeated ||
		slices.ContainsFunc(grappler.Conditions, func(k string) bool { return slices.Contains(incapacitating, k) })
}

// playerDown says one of two combatants is a player's character at 0 hit points, dead or
// not yet revived: it holds nobody and is held by nobody (SRD 5.1, "Grappled": the grappler
// is incapacitated).
func (s *Service) playerDown(ctx context.Context, c *combatTx, pair ...playdb.Combatant) (bool, error) {
	for _, who := range pair {
		if who.Kind != kindPlayer {
			continue
		}
		down, err := s.isDown(ctx, c.tx, c.session.CampaignID, who)
		if err != nil {
			return false, err
		}
		if down {
			return true, nil
		}
	}
	return false, nil
}

// holdEnds says whether a hold no longer holds: it is broken, a player's character is down,
// or the grappled creature is out of the grappler's reach and farther than it was taken.
func (s *Service) holdEnds(ctx context.Context, c *combatTx, by map[string]playdb.Combatant, h playdb.CombatHold) (bool, error) {
	if holdBroken(by, h) {
		return true, nil
	}
	grappled, grappler := by[h.GrappledID], by[h.GrapplerID]
	down, err := s.playerDown(ctx, c, grappler, grappled)
	if err != nil || down {
		return down, err
	}
	if isTheatre(c.enc) || !placed(grappled) || !placed(grappler) {
		return false, nil
	}
	dist, _ := distanceFt(slices.Collect(maps.Values(by)), grappler, grappled)
	missing, err := s.beyondReachFt(ctx, c.tx, c.session.CampaignID, grappler, dist)
	return missing > 0 && dist > h.TakenFt, err
}

// pruneHolds ends the grapples that no longer hold, after any change of a combat (SRD 5.1,
// Conditions, Grappled): the condition ends when the grappler is incapacitated (or out of the
// fight), or when an effect removes the grappled creature from the grappler's reach (a push, a
// forced move, a teleport); and when the master took the condition off, the hold goes with it.
// gone is a combatant about to be deleted, "" for none: its holds end as if it were out of the fight.
func (s *Service) pruneHolds(ctx context.Context, c *combatTx, gone string) error {
	if c.enc.ID == "" {
		return nil
	}
	holds, err := c.q.ListHolds(ctx, c.enc.ID)
	if err != nil || len(holds) == 0 {
		return err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	by := combatantsByID(cs)
	delete(by, gone)
	for _, h := range holds {
		ends, err := s.holdEnds(ctx, c, by, h)
		if err != nil {
			return err
		}
		if !ends {
			continue
		}
		c.endedHolds = append(c.endedHolds, h)
		if err := endHold(ctx, c, by, h); err != nil {
			return err
		}
		// The hold was on the one held, on who sees it and on the holder's drag. A player's creature is never hidden, so
		// see reaches the player of the one held.
		c.released.see(h.GrappledID)
		c.released.own = append(c.released.own, by[h.GrapplerID])
	}
	return nil
}

// endHold lets go of a hold that ended: the conditions it gave go from a creature still in
// the fight, and the row goes either way.
func endHold(ctx context.Context, c *combatTx, by map[string]playdb.Combatant, h playdb.CombatHold) error {
	if grappled, ok := by[h.GrappledID]; ok {
		return releaseHold(ctx, c, grappled, h)
	}
	if err := c.q.DeleteHold(ctx, h.GrappledID); err != nil {
		return fmt.Errorf("end the hold: %w", err)
	}
	return nil
}
