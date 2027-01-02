package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/resourcepool"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// GiveBardicInspiration implements playv1connect.ResourceServiceHandler.
func (s *Service) GiveBardicInspiration(
	ctx context.Context,
	req *connect.Request[playv1.GiveBardicInspirationRequest],
) (*connect.Response[playv1.GiveBardicInspirationResponse], error) {
	fr, err := s.flowRequest(ctx, req.Msg.GetCampaignId(), req.Msg.GetEncounterId(), req.Msg.GetActorId(), req.Msg.GetTargetId(), req.Msg.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	if fr.targetID == "" {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("combatant not found"))
	}
	m := fr.m
	var made actionEvent
	var after *playv1.CharacterVitals
	res, err := s.write(ctx, combatWrite{m: m, key: fr.key, hash: idem.Hash(req.Msg), kind: eventActionTaken, encounterID: fr.encID}, func(c *combatTx) (any, error) {
		after = nil
		var err error
		if made, after, err = s.bardicGiveIn(ctx, c, fr); err != nil {
			return nil, err
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "give bardic inspiration", err)
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read bardic inspiration", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !ev.Secret)
		s.publishVitals(ctx, m.CampaignID, after)
	})
	if err != nil {
		return nil, err
	}
	if after == nil {
		if cur, err := s.vitals.GetVitals(ctx, m.CampaignID, characterOf(out, ev.Actor)); err == nil {
			after = cur
		}
	}
	return connect.NewResponse(&playv1.GiveBardicInspirationResponse{Encounter: out, Vitals: after}), nil
}

// bardicGiveIn is the change of GiveBardicInspiration: the flow, a fit target, the use spent,
// the die given. It returns the event and the bard's vitals after.
func (s *Service) bardicGiveIn(ctx context.Context, c *combatTx, fr flowRequest) (actionEvent, *playv1.CharacterVitals, error) {
	f, err := s.startFlow(ctx, c, fr.m, fr.actorID, bardicInspirationFt)
	if err != nil {
		return actionEvent{}, nil, err
	}
	target, dieSize, err := s.bardicTargetOf(ctx, c, f, fr)
	if err != nil {
		return actionEvent{}, nil, err
	}
	after, err := s.spendResource(ctx, c, f.who.CharacterID, rules.BardicInspirationKey, 1)
	if err != nil {
		return actionEvent{}, after, err
	}
	expires := clamp32(rules.BardicInspirationExpiry(int(c.enc.Round)), 1, math.MaxInt32)
	sides := clamp32(dieSize, 0, math.MaxInt32)
	if err := c.q.SetCombatantInspirationDie(ctx, playdb.SetCombatantInspirationDieParams{ID: target.ID, Sides: &sides, FromID: &f.who.ID, ExpiresRound: &expires}); err != nil {
		return actionEvent{}, after, fmt.Errorf("give the die: %w", err)
	}
	f.made.Target = target.ID
	f.made.Res = &resourceEvent{Kind: resBardicGive, Spent: 1, Sides: sides, ExpiresRound: expires}
	made, err := s.finishFlow(ctx, c, f)
	return made, after, err
}

// bardicTargetOf finds the creature the bard speaks to and checks that it can get a die and
// that the bard has the feature; it returns the target and the size of the bard's die.
func (s *Service) bardicTargetOf(ctx context.Context, c *combatTx, f *resourceFlow, fr flowRequest) (playdb.Combatant, int, error) {
	target, err := findCombatant(f.cs, fr.targetID, f.v)
	if err != nil {
		return target, 0, err
	}
	if target.Defeated {
		return target, 0, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_DEFEATED, "the target is defeated")
	}
	sheet, err := s.sheetOf(ctx, c.tx, fr.m.CampaignID, f.who)
	if err != nil {
		return target, 0, err
	}
	if sheet.BardicDie == 0 {
		return target, 0, resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NOT_AVAILABLE, "the character does not have this feature")
	}
	if reason := s.inspirationRefusal(c, f, target); reason != "" {
		return target, 0, resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_TARGET_REFUSED, "the creature cannot get a die")
	}
	return target, sheet.BardicDie, nil
}

// holdsDie says the combatant holds a Bardic Inspiration die that has not run out
// in the round.
func holdsDie(c playdb.Combatant, round int32) bool {
	return c.InspirationSides != nil && c.InspirationExpiresRound != nil && *c.InspirationExpiresRound >= round
}

// inspirationRefusal is why the target cannot be given a die, "" when it can: it is
// not the bard, it is within 60 feet (on a map), it can hear, and it holds no die.
func (s *Service) inspirationRefusal(c *combatTx, f *resourceFlow, target playdb.Combatant) string {
	t := rules.BardicInspirationTarget{
		IsBard:  target.ID == f.who.ID,
		OnMap:   !isTheatre(c.enc) && placed(f.who) && placed(target),
		CanHear: !slices.Contains(target.Conditions, "condition:deafened"),
		HasDie:  holdsDie(target, c.enc.Round),
	}
	if t.OnMap {
		d, _ := distanceFt(coverPool(f.cs, f.v), f.who, target)
		t.Distance = int(d)
	}
	if !f.v.master && !isTheatre(c.enc) && (!placed(f.who) || !placed(target)) {
		return "Sem posição no mapa"
	}
	return rules.BardicInspirationRefusal(t)
}

// bardicGiveBack gives back the use of Bardic Inspiration and takes the die from the
// creature it was given to.
func (u *undoer) bardicGiveBack(ctx context.Context, ev actionEvent, who playdb.Combatant) error {
	v, err := u.s.spendResource(ctx, u.c, who.CharacterID, rules.BardicInspirationKey, -ev.Res.Spent)
	if err != nil {
		return err
	}
	u.keep(v)
	if target, ok := u.find(ev.Target); ok {
		if err := u.c.q.SetCombatantInspirationDie(ctx, playdb.SetCombatantInspirationDieParams{ID: target.ID}); err != nil {
			return fmt.Errorf("take the die back: %w", err)
		}
	}
	return nil
}

// inspirationDieView is the Bardic Inspiration die a combatant holds, as the viewer
// may read it: the master and the holder's player only (the others see the bard spend
// a use, not who holds the die). A die that has run out is no die.
func inspirationDieView(cs []playdb.Combatant, c playdb.Combatant, round int32, v combatViewer) *playv1.InspirationDie {
	if !holdsDie(c, round) || (!v.master && !v.owns(c)) {
		return nil
	}
	out := &playv1.InspirationDie{Sides: *c.InspirationSides, ExpiresAtRound: *c.InspirationExpiresRound, FromCombatantId: conv.OrZero(c.InspirationFrom)}
	if i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == out.FromCombatantId }); i >= 0 {
		out.FromLabel = cs[i].Label
	}
	return out
}

// bardicInspirationTargets lists who the bard can speak to, each with the reason it cannot
// get a die when it cannot.
func bardicInspirationTargets(terrain grid.Terrain, cs []playdb.Combatant, who playdb.Combatant, v combatViewer, enc playdb.Encounter) *playv1.ResourceTargets {
	theatre := isTheatre(enc)
	voice := resourcepool.ResourceList(bardicInspirationFt)
	byID := map[string]playdb.Combatant{}
	for _, c := range cs {
		byID[c.ID] = c
	}
	for _, t := range targetsFor(terrain, cs, who, v, rules.BardicInspirationRangeFt, targetScope{theatre: theatre, helps: true}) {
		voice.Targets = append(voice.Targets, &playv1.ResourceTarget{Target: t, DisabledReasonPt: bardicTargetReason(t, byID[t.GetCombatantId()], theatre, enc.Round)})
	}
	return voice
}

// bardicTargetReason is why a creature in reach cannot get a die, "" when it can.
func bardicTargetReason(t *playv1.TargetInReach, c playdb.Combatant, theatre bool, round int32) string {
	target := rules.BardicInspirationTarget{
		OnMap:   !theatre && t.DistanceFt != nil,
		CanHear: !slices.Contains(c.Conditions, "condition:deafened"),
		HasDie:  holdsDie(c, round),
	}
	if t.DistanceFt != nil {
		target.Distance = int(t.GetDistanceFt())
	}
	reason := rules.BardicInspirationRefusal(target)
	if t.GetTooFar() && reason == "" {
		reason = "Além de 18 m"
	}
	return reason
}
