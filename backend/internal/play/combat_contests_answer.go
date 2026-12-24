package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// contestAnswer is a RespondContest request read and checked: everything the transaction
// needs that does not come from the database.
type contestAnswer struct {
	m         authz.Membership
	key       string
	encID     string
	contestID string
	skill     playv1.ContestSkill
	// leave says the player leaves the roll to the master (no roll is read then).
	leave bool
	in    checkInput
	// spend is the request's spend_favor (favor_spend.go).
	spend bool
	// req is the request, kept when a reaction window holds the roll.
	req *playv1.RespondContestRequest
}

// parseContestAnswer is the first phase of RespondContest: read and validate the request of a
// member (the caller of the RPC, or the one a held roll is replayed as).
func parseContestAnswer(m authz.Membership, msg *playv1.RespondContestRequest) (contestAnswer, error) {
	key, encID, err := parseCall(msg.GetIdempotencyKey(), msg.GetEncounterId())
	if err != nil {
		return contestAnswer{}, err
	}
	contestID, err := parseCombatID(msg.GetContestId(), "contest")
	if err != nil {
		return contestAnswer{}, err
	}
	ans := contestAnswer{m: m, key: key, encID: encID, contestID: contestID, skill: msg.GetSkill(), leave: msg.GetDeferToMaster(), spend: msg.GetSpendFavor(), req: msg}
	if ans.skill == playv1.ContestSkill_CONTEST_SKILL_UNSPECIFIED {
		ans.skill = playv1.ContestSkill_CONTEST_SKILL_ATHLETICS
	}
	switch {
	case !ans.leave:
		if ans.in, err = parseCheckInput(msg.GetRoll()); err != nil {
			return contestAnswer{}, err
		}
	case m.Role == authz.RoleMaster:
		return contestAnswer{}, connect.NewError(connect.CodeInvalidArgument, errors.New("the master rolls himself: leaveto_master is the player's"))
	}
	return ans, nil
}

// answerRun is what one RespondContest transaction knows as it goes: the request, the combat
// as read, the contest and its sides.
type answerRun struct {
	ans       contestAnswer
	c         *combatTx
	cs        []playdb.Combatant
	v         combatViewer
	row       playdb.CombatContest
	initiator playdb.Combatant
	defender  playdb.Combatant
	// skillKey is the skill the defender rolls (or the one it chose, when it leaves the roll).
	skillKey string
}

// sidesOfContest finds the two sides of a contest and refuses a caller who owns neither
// the side that acts (the defender for an answer, the initiator for a shove's choice): a
// player who is not in the contest does not know it exists.
func sidesOfContest(cs []playdb.Combatant, row playdb.CombatContest, v combatViewer, ownerIsDefender bool, deniedMsg string) (initiator, defender playdb.Combatant, err error) {
	initiator, okI := combatantByID(cs, row.InitiatorID)
	defender, okD := combatantByID(cs, row.DefenderID)
	if !okI || !okD {
		return initiator, defender, errNotAwaiting()
	}
	owner, other := initiator, defender
	if ownerIsDefender {
		owner, other = defender, initiator
	}
	if !v.master && !v.owns(owner) {
		if !v.owns(other) {
			return initiator, defender, connect.NewError(connect.CodeNotFound, errors.New("contest not found"))
		}
		return initiator, defender, connect.NewError(connect.CodePermissionDenied, errors.New(deniedMsg))
	}
	return initiator, defender, nil
}

// answerSkillKey is the skill the defender rolls: an escape is contested by the grappler's
// Athletics, and a roll the player left to the master uses the player's choice.
func answerSkillKey(row playdb.CombatContest, skill playv1.ContestSkill, previous *contestRoll, deferred bool) string {
	switch {
	case row.Purpose == contestrule.PurposeEscape:
		return contestrule.SkillAthletics
	case deferred:
		return previous.Skill
	}
	return contestrule.SkillKeyOf(skill)
}

// readAnswerRun is the read-and-validate phase of the transaction: the combat runs, the
// contest is the caller's to answer and waits for an answer from them.
func (s *Service) readAnswerRun(ctx context.Context, c *combatTx, ans contestAnswer) (*answerRun, error) {
	if err := mustBeRunning(c); err != nil {
		return nil, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	v := c.viewer(ans.m, cs)
	row, err := c.q.GetContest(ctx, playdb.GetContestParams{EncounterID: c.enc.ID, ID: ans.contestID})
	if err != nil {
		return nil, contestNotFound(err)
	}
	initiator, defender, err := sidesOfContest(cs, row, v, true, "only the one that answers or the master may do this")
	if err != nil {
		return nil, err
	}
	if row.Status != contestrule.AwaitingDefender || row.Kind != contestrule.KindContest {
		return nil, errNotAwaiting()
	}
	previous, err := decodeRoll(row.DefenderRoll)
	if err != nil {
		return nil, err
	}
	deferred := previous != nil && previous.Deferred
	if deferred && !v.master {
		return nil, errNotAwaiting() // it waits for the master now
	}
	return &answerRun{
		ans: ans, c: c, cs: cs, v: v, row: row, initiator: initiator, defender: defender,
		skillKey: answerSkillKey(row, ans.skill, previous, deferred),
	}, nil
}

// leaveRollToMaster keeps the player's choice of skill and leaves the roll to the master.
func leaveRollToMaster(ctx context.Context, r *answerRun) error {
	stored, err := encodeRoll(contestRoll{Skill: r.skillKey, Deferred: true})
	if err != nil {
		return err
	}
	if _, err := r.c.q.SetContestAnswered(ctx, playdb.SetContestAnsweredParams{
		EncounterID: r.c.enc.ID, ID: r.row.ID, DefenderRoll: stored, Winner: nil, Status: contestrule.AwaitingDefender, ResolvedAt: nil,
	}); err != nil {
		return fmt.Errorf("leave the roll to the master: %w", err)
	}
	return nil
}

// gateContestDefender prepares the defender's check and puts its d20 through the gate, as the initiator's is.
func (s *Service) gateContestDefender(ctx context.Context, r *answerRun) (preparedCheck, gateResult, error) {
	if !r.v.master {
		if err := s.mustRollThisWay(ctx, r.c.tx, r.ans.m, r.ans.in.rollInput()); err != nil {
			return preparedCheck{}, gateResult{}, err
		}
	}
	p, err := s.prepareCheck(ctx, r.c, r.defender, r.skillKey, r.cs)
	if err != nil {
		return preparedCheck{}, gateResult{}, err
	}
	if p, err = s.favorOnCheck(ctx, r.c, p, r.defenderFavor()); err != nil {
		return preparedCheck{}, gateResult{}, err
	}
	gate, err := s.gateCheck(ctx, r.c, p, checkHold{kind: heldContest, key: r.ans.key, req: keptAs(r.ans.req), m: r.ans.m, who: r.defender, in: r.ans.in})
	return p, gate, err
}

// defenderFavor is what the defender's roll tells the helper about the Inspiration the request asks.
func (r *answerRun) defenderFavor() favorAsk {
	return favorAsk{
		Want: r.ans.spend, CharacterID: r.defender.CharacterID, Own: ownsCharacter(r.v, r.defender), Key: r.ans.key, Kind: heldContest, Rolls: true,
	}
}

// rollDefender rolls the defender's side, settles the contest and writes the answer. It
// returns the contest part of the event.
func (s *Service) rollDefender(ctx context.Context, r *answerRun, p preparedCheck, gate gateResult) (*contestrule.Event, error) {
	c := r.c
	roll, err := s.finishCheck(ctx, c, r.defender, r.cs, p, r.ans.in, gate)
	if err != nil {
		return nil, err
	}
	roll.ByMaster = r.v.master && !initiatorIsNPC(r.defender)
	stored, err := encodeRoll(roll)
	if err != nil {
		return nil, err
	}
	iRoll, err := decodeRoll(r.row.InitiatorRoll)
	if err != nil || iRoll == nil {
		return nil, fmt.Errorf("read the initiator's roll of contest %s: %w", r.row.ID, err)
	}
	winner := winnerKey(combat.CompareContest(int(iRoll.Total), int(roll.Total)))
	status, line, err := settleContest(ctx, c, r.row, winner, r.initiator, r.defender)
	if err != nil {
		return nil, err
	}
	resolvedAt := &c.now
	if status == contestrule.AwaitingOutcome {
		resolvedAt = nil
	}
	if _, err := c.q.SetContestAnswered(ctx, playdb.SetContestAnsweredParams{
		EncounterID: c.enc.ID, ID: r.row.ID, DefenderRoll: stored, Winner: &winner, Status: status, ResolvedAt: resolvedAt,
	}); err != nil {
		return nil, fmt.Errorf("answer the contest: %w", err)
	}
	return &contestrule.Event{Line: line, Waiting: status == contestrule.AwaitingOutcome}, nil
}

// winnerKey is a contest's winner as the table stores it.
func winnerKey(w combat.ContestWinner) string {
	switch w {
	case combat.ContestInitiator:
		return contestrule.WinnerInitiator
	case combat.ContestDefender:
		return contestrule.WinnerDefender
	case combat.ContestTie:
	}
	return contestrule.WinnerTie
}

// answerContestTx is the whole change of RespondContest: read and validate, then the
// deferral or the roll, then the event.
func (s *Service) answerContestTx(ctx context.Context, c *combatTx, ans contestAnswer, held **playv1.HeldRollOffer) (actionEvent, error) {
	r, err := s.readAnswerRun(ctx, c, ans)
	if err != nil {
		return actionEvent{}, err
	}
	part := &contestrule.Event{Waiting: true}
	if held, ok, err := s.holdContestAnswer(ctx, r); err != nil || ok {
		return held, err
	}
	if ans.leave {
		// The roll is the master's, later: the Inspiration has no d20 to go on now.
		if err = favorOnNoRoll(ans.spend, ownsCharacter(r.v, r.defender)); err == nil {
			err = leaveRollToMaster(ctx, r)
		}
	} else {
		var (
			p    preparedCheck
			gate gateResult
		)
		if p, gate, err = s.gateContestDefender(ctx, r); err != nil {
			return actionEvent{}, err
		}
		if gate.Held != nil { // the d20 is kept for a question: only the held roll is written
			*held = s.heldCheckOffer(ctx, c, gate)
			return actionEvent{}, nil
		}
		part, err = s.rollDefender(ctx, r, p, gate)
	}
	if err != nil {
		return actionEvent{}, err
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	c.characterID = &r.defender.CharacterID
	part.ContestID, part.Purpose = r.row.ID, r.row.Purpose
	return actionEvent{
		Round: c.enc.Round, Secret: secretOf(r.initiator, r.defender), Actor: r.initiator.ID, Target: r.defender.ID, Contest: part,
	}, nil
}

// RespondContest implements playv1connect.ContestServiceHandler.
func (s *Service) RespondContest(
	ctx context.Context,
	req *connect.Request[playv1.RespondContestRequest],
) (*connect.Response[playv1.RespondContestResponse], error) {
	m, err := heldMember(ctx, req.Msg.GetCampaignId()) // a held roll's answer runs this again as the roller
	if err != nil {
		return nil, err
	}
	return s.respondContest(ctx, m, req.Msg)
}

// respondContest is RespondContest as a member: also what the replay of a held roll runs.
func (s *Service) respondContest(ctx context.Context, m authz.Membership, msg *playv1.RespondContestRequest) (*connect.Response[playv1.RespondContestResponse], error) {
	ans, err := parseContestAnswer(m, msg)
	if err != nil {
		return nil, err
	}
	kind := eventContestResolved
	if ans.leave {
		kind = eventContestDeferred
	}
	var (
		made actionEvent
		held *playv1.HeldRollOffer
	)
	res, err := s.write(ctx, combatWrite{m: ans.m, key: ans.key, hash: idem.Hash(msg), kind: kind, encounterID: ans.encID}, func(c *combatTx) (any, error) {
		made, held = actionEvent{}, nil
		var err error
		if made, err = s.answerContestTx(ctx, c, ans, &held); err != nil {
			return nil, err
		}
		if held != nil { // the d20 is kept for a question: only the held roll is written
			return nil, nil
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "answer a contest", err)
	}
	if held != nil {
		enc, err := s.finish(ctx, ans.m, res, s.changed(ans.m.CampaignID))
		if err != nil {
			return nil, err
		}
		return connect.NewResponse(&playv1.RespondContestResponse{Encounter: enc, HeldRollOffer: held}), nil
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read the contest", err)
	}
	return contestResponse(ctx, s, ans.m, res, ev, func(out *playv1.Encounter, view *playv1.ContestView) *playv1.RespondContestResponse {
		return &playv1.RespondContestResponse{Encounter: out, Contest: view}
	})
}
