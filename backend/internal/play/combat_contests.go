package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/play/rulewarn"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// Grapple, shove and escape (SRD 5.1, "Contests", "Grappling", "Shoving a Creature").
//
// A grapple or a shove is a special melee attack of the Attack action: it replaces one
// attack, and instead of an attack roll the two sides roll Strength (Athletics) against
// Strength (Athletics) or Dexterity (Acrobatics), the defender's choice. The initiator
// rolls first (StartContest, which spends the attack in the same transaction); the
// defender answers (RespondContest): the player for their own character, the master for
// an NPC. The higher total wins and a tie changes nothing. A won grapple makes the
// target Grappled (the condition, and combat_holds says who holds it); a won shove waits
// for its winner's choice between knocking prone and pushing 5 feet (ResolveShove); an
// escape is the grappled creature's action, against the grappler's Athletics or against
// the fixed escape DC of a grapple that came from an attack.
//
// What each side reads (RN-10, RN-20): the player reads their own roll and who won,
// never the total, the skill or the escape DC of an NPC, nor the other player's total.
//
// The contest waits without a timeout; the master may answer for anyone or close it.
// The wait is a reaction window of kind CONTEST (combat_contests_window.go).

// mustBeRunning refuses a contest call when the combat is not running.
func mustBeRunning(c *combatTx) error {
	if err := notEnded(c.enc); err != nil {
		return err
	}
	if c.enc.Status != statusActive {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE, "the combat is not running")
	}
	return nil
}

// attackRefusal is why the turn has no attack of the Attack action left for a grapple or a shove, nil when it has one: it
// is the action when it is the first, the next attack of the Attack action when Extra Attack leaves one (SRD 5.1,
// "Grappling": the special attack replaces one of them).
func attackRefusal(who playdb.Combatant, sheet link.Sheet) error {
	perAction := max(sheet.AttacksPerAction, 1)
	last, hasLast := lastAttack(sheet, who)
	castCantrip := hasLast && last.WholeAction() // the action went to a cantrip: no Attack action attacks left
	turn := turnOfAttacks(who, sheet.AttacksReplaced)
	switch {
	case !castCantrip && combat.AttacksLeft(perAction, turn) > 0:
		return nil
	case !castCantrip && who.AttacksMade > 0 && perAction > 1:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ATTACKS_USED, "the Attack action made all its attacks")
	}
	return errActionUsed()
}

// spendAttack spends the attack that attackRefusal asked about.
func spendAttack(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	if err := spendAction(ctx, c, who); err != nil {
		return err
	}
	if err := c.q.SetCombatantAttacksMade(ctx, playdb.SetCombatantAttacksMadeParams{ID: who.ID, AttacksMade: who.AttacksMade + 1}); err != nil {
		return fmt.Errorf("count the attack: %w", err)
	}
	if who.ActionAttackKey == nil {
		// The Attack action was taken (Flurry of Blows may follow); a later weapon attack
		// replaces this mark with its own.
		contestKey := combat.ContestAttackKey
		if err := c.q.SetCombatantAttackState(ctx, playdb.SetCombatantAttackStateParams{ID: who.ID, ActionAttackKey: &contestKey, BonusAttacksLeft: who.BonusAttacksLeft}); err != nil {
			return fmt.Errorf("mark the Attack action: %w", err)
		}
	}
	return nil
}

// spendAction marks the action of a combatant used; the caller asked whether it was free.
func spendAction(ctx context.Context, c *combatTx, who playdb.Combatant) error {
	if err := c.q.SetCombatantEconomy(ctx, playdb.SetCombatantEconomyParams{
		ID: who.ID, ActionUsed: true, BonusActionUsed: who.BonusActionUsed, ReactionUsed: who.ReactionUsed, Dashed: who.Dashed,
	}); err != nil {
		return fmt.Errorf("spend the action: %w", err)
	}
	return nil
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

// settleContest applies what a contest decided: the grapple, the escape, or the shove that
// waits for its choice. It returns the status the contest has now and the log line (empty
// when there is none yet).
func settleContest(ctx context.Context, c *combatTx, row playdb.CombatContest, winner string, initiator, defender playdb.Combatant) (status, line string, err error) {
	won := winner == contestrule.WinnerInitiator
	switch row.Purpose {
	case contestrule.PurposeGrapple:
		if !won {
			return contestrule.Resolved, contestrule.LineGrappleFailed, nil
		}
		if immune, err := c.immuneToCondition(ctx, defender, condGrappled); err != nil || immune {
			return contestrule.Resolved, contestrule.LineGrappleFailed, err
		}
		return contestrule.Resolved, contestrule.LineGrappled, applyGrapple(ctx, c, initiator, defender, row.EscapeDc, row.ID, nil, false)
	case contestrule.PurposeEscape:
		if !won {
			return contestrule.Resolved, contestrule.LineEscapeFailed, nil
		}
		hold, err := holdOfGrappled(ctx, c, initiator.ID)
		if err != nil {
			return "", "", err
		}
		return contestrule.Resolved, contestrule.LineEscaped, releaseHold(ctx, c, initiator, hold)
	case contestrule.PurposeShove:
		if !won {
			return contestrule.Resolved, contestrule.LineShoveFailed, nil
		}
		return contestrule.AwaitingOutcome, "", nil
	}
	return contestrule.Resolved, "", nil
}

// resolveEscape picks the grappler as the defender of an escape and spends the action; a
// hold that came from an attack makes the contest a fixed DC.
func (s *Service) resolveEscape(ctx context.Context, r *contestRun) error {
	hold, ok := holdOn(holdsOf(r.holds), r.initiator)
	if !ok {
		return errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_GRAPPLED, "the combatant is not grappled")
	}
	grappler, ok := combatantByID(r.cs, hold.GrapplerID)
	if !ok {
		return errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_NOT_GRAPPLED, "the combatant is not grappled")
	}
	r.defender = grappler
	if hold.EscapeDc != nil {
		r.row.Kind, r.row.EscapeDc = contestrule.KindEscapeDC, hold.EscapeDc
	}
	return nil
}

// initiatorIsNPC says the combatant is not a player's.
func initiatorIsNPC(c playdb.Combatant) bool { return c.UserID == nil }

// beyondReachFt is how far dist is past the reach of who's grapple and shove (naturalReachFt); a gone sheet reaches 5 ft.
func (s *Service) beyondReachFt(ctx context.Context, tx pgx.Tx, campaignID string, who playdb.Combatant, dist int32) (int32, error) {
	if dist <= reach.TouchFt {
		return 0, nil // no sheet read: every creature reaches this far
	}
	sheet, err := s.sheetOf(ctx, tx, campaignID, who)
	if err := ignoreGone(err); err != nil {
		return 0, err
	}
	ft, err := s.naturalReachFt(ctx, tx, campaignID, who, sheet)
	return reach.Past(ft, dist), err
}

// mustBeInReach checks that the target is a size the combatant may grapple or shove and then within its reach (SRD 5.1,
// "Grappling"), for every initiator: a player is refused and the master is warned (#1209, #1252).
func (s *Service) mustBeInReach(ctx context.Context, c *combatTx, v combatViewer, cs []playdb.Combatant, who, target playdb.Combatant) error {
	if !combat.CanGrappleOrShove(who.Size, target.Size) {
		big := rulewarn.Break{Rule: playv1.MasterRule_MASTER_RULE_GRAPPLE_SIZE, Breaker: who.ID, Target: target.ID}
		if err := c.warn.Take(v.mayGoPast(), big, errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_TARGET_TOO_BIG, "the target is more than one size larger")); err != nil {
			return err
		}
	}
	return c.takeReach(v.mayGoPast(), coverPool(cs, v), who, target, "the target is beyond your reach", func(dist int32) (int32, error) {
		return s.beyondReachFt(ctx, c.tx, c.session.CampaignID, who, dist)
	})
}

// contestNotFound is a contest that is not in the combat.
func contestNotFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, errors.New("contest not found"))
	}
	return fmt.Errorf("find the contest: %w", err)
}

// contestClose is a CloseContest request read and checked.
type contestClose struct {
	m         authz.Membership
	key       string
	encID     string
	contestID string
}

// parseContestClose is the first phase of CloseContest: only the master closes, and the
// member is checked before any id is parsed.
func parseContestClose(ctx context.Context, msg *playv1.CloseContestRequest) (contestClose, error) {
	m, key, encID, err := masterCall(ctx, msg.GetCampaignId(), msg.GetIdempotencyKey(), msg.GetEncounterId())
	if err != nil {
		return contestClose{}, err
	}
	contestID, err := parseCombatID(msg.GetContestId(), "contest")
	if err != nil {
		return contestClose{}, err
	}
	return contestClose{m: m, key: key, encID: encID, contestID: contestID}, nil
}

// closeContestTx is the whole change of CloseContest: a contest that waits for its defender
// or for its winner's choice ends CLOSED, with what was decided so far kept.
func (s *Service) closeContestTx(ctx context.Context, c *combatTx, req contestClose) (actionEvent, error) {
	if err := notEnded(c.enc); err != nil {
		return actionEvent{}, err
	}
	row, err := c.q.GetContest(ctx, playdb.GetContestParams{EncounterID: c.enc.ID, ID: req.contestID})
	if err != nil {
		return actionEvent{}, contestNotFound(err)
	}
	if row.Status != contestrule.AwaitingDefender && row.Status != contestrule.AwaitingOutcome {
		return actionEvent{}, errNotAwaiting()
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return actionEvent{}, err
	}
	initiator, _ := combatantByID(cs, row.InitiatorID)
	defender, _ := combatantByID(cs, row.DefenderID)
	if _, err := c.q.SetContestState(ctx, playdb.SetContestStateParams{EncounterID: c.enc.ID, ID: row.ID, Status: contestrule.Closed, ShoveOutcome: row.ShoveOutcome, ResolvedAt: &c.now}); err != nil {
		return actionEvent{}, fmt.Errorf("close the contest: %w", err)
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	return actionEvent{
		Round: c.enc.Round, Secret: secretOf(initiator, defender), Actor: initiator.ID, Target: defender.ID,
		Contest: &contestrule.Event{ContestID: row.ID, Purpose: row.Purpose, Line: contestrule.LineClosed},
	}, nil
}

// CloseContest implements playv1connect.ContestServiceHandler.
func (s *Service) CloseContest(
	ctx context.Context,
	req *connect.Request[playv1.CloseContestRequest],
) (*connect.Response[playv1.CloseContestResponse], error) {
	cl, err := parseContestClose(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var made actionEvent
	res, err := s.write(ctx, combatWrite{m: cl.m, key: cl.key, hash: idem.Hash(req.Msg), kind: eventContestClosed, encounterID: cl.encID}, func(c *combatTx) (any, error) {
		made = actionEvent{}
		var err error
		if made, err = s.closeContestTx(ctx, c, cl); err != nil {
			return nil, err
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "close a contest", err)
	}
	out, err := s.finish(ctx, cl.m, res, s.changed(cl.m.CampaignID))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.CloseContestResponse{Encounter: out}), nil
}
