package play

import (
	"context"
	"errors"
	"math"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
)

// CreateSpellSlot implements playv1connect.ResourceServiceHandler: Flexible Casting's
// "Criar espaço".
func (s *Service) CreateSpellSlot(
	ctx context.Context,
	req *connect.Request[playv1.CreateSpellSlotRequest],
) (*connect.Response[playv1.CreateSpellSlotResponse], error) {
	fr, err := s.flowRequest(ctx, req.Msg.GetCampaignId(), req.Msg.GetEncounterId(), req.Msg.GetActorId(), "", req.Msg.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	level := int(req.Msg.GetSlotLevel())
	if level < 1 || level > maxSlotLevel {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("slot_level must be 1 to 9"))
	}
	enc, vit, cost, err := s.flexible(ctx, fr, idem.Hash(req.Msg), resCreateSlot, level)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.CreateSpellSlotResponse{Encounter: enc, Vitals: vit, Cost: cost}), nil
}

// ConvertSpellSlot implements playv1connect.ResourceServiceHandler: Flexible Casting's
// "Converter espaço".
func (s *Service) ConvertSpellSlot(
	ctx context.Context,
	req *connect.Request[playv1.ConvertSpellSlotRequest],
) (*connect.Response[playv1.ConvertSpellSlotResponse], error) {
	fr, err := s.flowRequest(ctx, req.Msg.GetCampaignId(), req.Msg.GetEncounterId(), req.Msg.GetActorId(), "", req.Msg.GetIdempotencyKey())
	if err != nil {
		return nil, err
	}
	level := int(req.Msg.GetSlotLevel())
	if level < 1 || level > maxSlotLevel {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("slot_level must be 1 to 9"))
	}
	enc, vit, gain, err := s.flexible(ctx, fr, idem.Hash(req.Msg), resConvert, level)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.ConvertSpellSlotResponse{Encounter: enc, Vitals: vit, Gain: gain}), nil
}

// maxSlotLevel is the highest spell level.
const maxSlotLevel = 9

// flexible is Flexible Casting, both ways: a bonus action of the sorcerer's turn that
// creates a slot from sorcery points (kind resCreateSlot) or turns a free slot into
// points (resConvert). It returns the combat, the sorcerer's vitals after and the points
// the slot cost or gave.
func (s *Service) flexible(ctx context.Context, fr flowRequest, hash *string, kind string, level int) (*playv1.Encounter, *playv1.CharacterVitals, int32, error) {
	m := fr.m
	var made actionEvent
	var after *playv1.CharacterVitals
	res, err := s.write(ctx, combatWrite{m: m, key: fr.key, hash: hash, kind: eventActionTaken, encounterID: fr.encID}, func(c *combatTx) (any, error) {
		after = nil
		var err error
		if made, after, err = s.flexibleIn(ctx, c, fr, kind, level); err != nil {
			return nil, err
		}
		return made, nil
	})
	if err != nil {
		return nil, nil, 0, s.dbError(ctx, "use flexible casting", err)
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, nil, 0, s.dbError(ctx, "read flexible casting", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !ev.Secret)
		s.publishVitals(ctx, m.CampaignID, after)
	})
	if err != nil {
		return nil, nil, 0, err
	}
	if after == nil { // a retry: the vitals as they are now
		if cur, err := s.vitals.GetVitals(ctx, m.CampaignID, characterOf(out, ev.Actor)); err == nil {
			after = cur
		}
	}
	points := int32(0)
	if ev.Res != nil {
		points = ev.Res.Spent + ev.Res.Gained
	}
	return out, after, points, nil
}

// flexibleIn is the change of Flexible Casting: the flow of the feature action, the keeper's
// slot, the event. It returns the event and the sorcerer's vitals after.
func (s *Service) flexibleIn(ctx context.Context, c *combatTx, fr flowRequest, kind string, level int) (actionEvent, *playv1.CharacterVitals, error) {
	action := flexibleCreate
	if kind == resConvert {
		action = flexibleConvert
	}
	f, err := s.startFlow(ctx, c, fr.m, fr.actorID, action)
	if err != nil {
		return actionEvent{}, nil, err
	}
	var after *playv1.CharacterVitals
	var points int
	if kind == resCreateSlot {
		_, after, points, err = s.vitals.CreateSpellSlot(ctx, c.tx, fr.m.CampaignID, f.who.CharacterID, level)
	} else {
		_, after, points, err = s.vitals.ConvertSpellSlot(ctx, c.tx, fr.m.CampaignID, f.who.CharacterID, level)
	}
	if err != nil {
		return actionEvent{}, after, resourceError(err)
	}
	f.made.Res = &resourceEvent{Kind: kind, SlotLevel: clamp32(level, 0, maxSlotLevel)}
	if kind == resCreateSlot {
		f.made.Res.Spent = clamp32(points, 0, math.MaxInt32)
	} else {
		f.made.Res.Gained = clamp32(points, 0, math.MaxInt32)
	}
	made, err := s.finishFlow(ctx, c, f)
	return made, after, err
}
