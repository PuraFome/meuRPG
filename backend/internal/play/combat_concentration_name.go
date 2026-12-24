package play

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Who reads that a combatant concentrates, and on what (RN-22, RN-10), and the master's choice of the
// second (SetConcentrationNameSeen).

// concentrationTold says the combatant concentrates on a spell that everyone who sees it is told of: the concentration that
// holds a readied spell is the master's and the owner's (RN-10).
func concentrationTold(c playdb.Combatant) bool {
	return c.ConcentrationSpell != nil && *c.ConcentrationSpell != concentrationReadied
}

// readsConcentration says the viewer reads that the combatant, which they see, concentrates.
func (v combatViewer) readsConcentration(c playdb.Combatant) bool {
	return concentrationTold(c) || (c.ConcentrationSpell != nil && v.readsEveryConcentrationOf(c))
}

// readsConcentrationName says the viewer reads the name of what the combatant concentrates on: the
// master and the owner always, anyone else as the master chose, or by the side when nothing was chosen.
func (v combatViewer) readsConcentrationName(c playdb.Combatant) bool {
	switch {
	case v.readsEveryConcentrationOf(c):
		return true
	case !v.readsConcentration(c):
		return false
	case c.ConcentrationNameSeen != nil:
		return *c.ConcentrationNameSeen
	}
	return c.Side == sidePartyKey
}

// SetConcentrationNameSeen implements playv1connect.CombatServiceHandler.
func (s *Service) SetConcentrationNameSeen(
	ctx context.Context,
	req *connect.Request[playv1.SetConcentrationNameSeenRequest],
) (*connect.Response[playv1.SetConcentrationNameSeenResponse], error) {
	call, err := readMasterTargetCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId(), req.Msg.GetCombatantId())
	if err != nil {
		return nil, err
	}
	seen := req.Msg.GetSeen()
	m := call.m
	res, err := s.write(ctx, combatWrite{m: m, key: call.key, hash: idem.Hash(req.Msg), kind: eventConcentrationNameSet, encounterID: call.encID}, func(c *combatTx) (any, error) {
		return s.concentrationNameIn(ctx, c, call, seen)
	})
	if err != nil {
		return nil, s.dbError(ctx, "choose who reads a concentration's name", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishConcentrationName(ctx, m.CampaignID, d, call.combID)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.SetConcentrationNameSeenResponse{Encounter: out}), nil
}

// concentrationNameIn is the change of SetConcentrationNameSeen.
func (s *Service) concentrationNameIn(ctx context.Context, c *combatTx, call masterTargetCall, seen bool) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	target, err := s.masterTargetOf(ctx, c, call)
	if err != nil {
		return nil, err
	}
	if err := c.q.SetCombatantConcentrationNameSeen(ctx, playdb.SetCombatantConcentrationNameSeenParams{ID: target.ID, ConcentrationNameSeen: &seen}); err != nil {
		return nil, fmt.Errorf("set who reads the concentration's name: %w", err)
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	c.characterID = &target.CharacterID
	return actionEvent{Round: c.enc.Round, Secret: true, Actor: target.ID, NameSeen: &seen}, nil
}

// publishConcentrationName tells of the choice: the hint goes to those who see the combatant when it
// concentrates on a spell they are told of, and to the master alone otherwise.
func (s *Service) publishConcentrationName(ctx context.Context, campaignID string, d *encounterData, combatantID string) {
	i := slices.IndexFunc(d.cs, func(c playdb.Combatant) bool { return c.ID == combatantID })
	if i < 0 || !concentrationTold(d.cs[i]) {
		s.publishEncounterChangedToMaster(ctx, campaignID, d.enc)
		return
	}
	s.publishEncounterChangedFor(ctx, campaignID, d, combatantID)
}
