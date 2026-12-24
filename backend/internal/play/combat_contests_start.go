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
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The escape DC a master may give a grapple that came from an attack (SRD 5.1: the
// monsters' "escape DC" runs from the low teens to the low twenties; the table's ceiling is
// the highest DC of any check).
const (
	minEscapeDC = 1
	maxEscapeDC = 40
)

// contestStart is a StartContest request read and checked: everything the transaction needs
// that does not come from the database.
type contestStart struct {
	m            authz.Membership
	key, encID   string
	initiatorID  string
	targetID     string // empty for an escape
	purpose      playv1.ContestPurpose
	purposeKey   string
	byAttack     bool // a grapple that came from an attack: the master says the DC, nobody rolls
	escapeDC     int32
	skill        playv1.ContestSkill
	maneuverKey  string
	maneuverFace int32
	in           checkInput
	// req is the request, kept when a reaction window holds the roll.
	req *playv1.StartContestRequest
}

// purposeKeyOf is a contest's purpose as the table stores it.
func purposeKeyOf(purpose playv1.ContestPurpose) (string, error) {
	switch purpose {
	case playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE:
		return contestrule.PurposeGrapple, nil
	case playv1.ContestPurpose_CONTEST_PURPOSE_SHOVE:
		return contestrule.PurposeShove, nil
	case playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE:
		return contestrule.PurposeEscape, nil
	case playv1.ContestPurpose_CONTEST_PURPOSE_UNSPECIFIED:
	}
	return "", connect.NewError(connect.CodeInvalidArgument, errors.New("purpose must be GRAPPLE, SHOVE or ESCAPE"))
}

// checkContestKind says whether the request is a grapple that came from an attack (kind
// ESCAPE_DC) and refuses the kinds and DCs that do not go together.
func checkContestKind(st *contestStart, kind playv1.ContestKind) error {
	st.byAttack = kind == playv1.ContestKind_CONTEST_KIND_ESCAPE_DC
	if st.byAttack && (st.purpose != playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE || st.m.Role != authz.RoleMaster) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("kind ESCAPE_DC is the master's grapple that came from an attack"))
	}
	if st.byAttack && (st.escapeDC < minEscapeDC || st.escapeDC > maxEscapeDC) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("escape_dc must be 1 to 40"))
	}
	if !st.byAttack && st.escapeDC != 0 {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("escape_dc is only for kind ESCAPE_DC"))
	}
	return nil
}

// checkContestSkill defaults the skill to Athletics and refuses what a purpose cannot use:
// only an escape may roll Acrobatics, and only a rolled grapple starts a maneuver.
func checkContestSkill(st *contestStart) error {
	if st.skill == playv1.ContestSkill_CONTEST_SKILL_UNSPECIFIED {
		st.skill = playv1.ContestSkill_CONTEST_SKILL_ATHLETICS
	}
	if st.skill == playv1.ContestSkill_CONTEST_SKILL_ACROBATICS && st.purpose != playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("a grapple or a shove is a Strength (Athletics) check"))
	}
	if st.maneuverKey != "" && (st.purpose != playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE || st.byAttack) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("a maneuver starts a GRAPPLE that is rolled"))
	}
	return nil
}

// parseContestStart is the first phase of StartContest: read and validate the request of a
// member (the caller of the RPC, or the one a held roll is replayed as).
func parseContestStart(m authz.Membership, msg *playv1.StartContestRequest) (contestStart, error) {
	key, encID, err := parseCall(msg.GetIdempotencyKey(), msg.GetEncounterId())
	if err != nil {
		return contestStart{}, err
	}
	st := contestStart{m: m, key: key, encID: encID, purpose: msg.GetPurpose(), escapeDC: msg.GetEscapeDc(), skill: msg.GetSkill(), maneuverKey: msg.GetManeuverKey(), maneuverFace: msg.GetManeuverFace(), req: msg}
	if st.initiatorID, err = parseCombatID(msg.GetInitiatorId(), "combatant"); err != nil {
		return contestStart{}, err
	}
	kind := msg.GetKind()
	if kind == playv1.ContestKind_CONTEST_KIND_UNSPECIFIED {
		kind = playv1.ContestKind_CONTEST_KIND_CONTEST
	}
	if st.purposeKey, err = purposeKeyOf(st.purpose); err != nil {
		return contestStart{}, err
	}
	if err := checkContestKind(&st, kind); err != nil {
		return contestStart{}, err
	}
	if st.purpose != playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE {
		if st.targetID, err = parseCombatID(msg.GetTargetId(), "combatant"); err != nil {
			return contestStart{}, err
		}
	}
	if err := checkContestSkill(&st); err != nil {
		return contestStart{}, err
	}
	if !st.byAttack {
		if st.in, err = parseCheckInput(msg.GetRoll()); err != nil {
			return contestStart{}, err
		}
	}
	st.in.spend = msg.GetSpendFavor()
	return st, nil
}

// contestRun is what one StartContest transaction knows as it goes: the request, the combat
// as read, the sides, the roll and the row it will write.
type contestRun struct {
	st        contestStart
	c         *combatTx
	cs        []playdb.Combatant
	v         combatViewer
	holds     []playdb.CombatHold
	initiator playdb.Combatant
	defender  playdb.Combatant
	row       playdb.InsertContestParams
	roll      *contestRoll
	man       link.Maneuver
	usedMan   bool
}

// readContestRun is the read-and-validate phase of the transaction: the combat runs, the
// initiator is the caller's to move now, and it has no contest waiting.
func (s *Service) readContestRun(ctx context.Context, c *combatTx, st contestStart) (*contestRun, error) {
	if err := mustBeRunning(c); err != nil {
		return nil, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	v := c.viewer(st.m, cs) // the fog: an NPC the player does not see is not found
	initiator, err := findCombatant(cs, st.initiatorID, v)
	if err != nil {
		return nil, err
	}
	if err := v.mayMove(cs, initiator); err != nil {
		return nil, err
	}
	open, err := c.q.ListUnansweredContestsOf(ctx, playdb.ListUnansweredContestsOfParams{EncounterID: c.enc.ID, InitiatorID: initiator.ID})
	if err != nil {
		return nil, fmt.Errorf("list the open contests: %w", err)
	}
	if len(open) > 0 {
		return nil, errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_CONTEST_OPEN, "a contest of this combatant waits already")
	}
	if err := s.mustActNow(ctx, c, initiator); err != nil {
		return nil, err
	}
	holds, err := c.q.ListHolds(ctx, c.enc.ID)
	if err != nil {
		return nil, fmt.Errorf("list the holds: %w", err)
	}
	return &contestRun{
		st: st, c: c, cs: cs, v: v, holds: holds, initiator: initiator,
		row: playdb.InsertContestParams{
			EncounterID: c.enc.ID, InitiatorID: initiator.ID, Round: c.enc.Round, CreatedAt: c.now, Purpose: st.purposeKey, Kind: contestrule.KindContest,
		},
	}, nil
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

// checkContestCost asks, before anything is rolled or spent, whether the turn still has what the contest costs: the action
// of an escape, the attack of a grapple or a shove, or the bonus action and a use of the maneuver that starts a grapple.
// A player is refused and the master is warned (#1260).
func (s *Service) checkContestCost(ctx context.Context, r *contestRun) error {
	switch {
	case r.st.purpose == playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE:
		if r.initiator.ActionUsed {
			return r.c.takeEconomy(r.v, r.initiator.ID, errActionUsed())
		}
		return nil
	case r.st.byAttack:
		return nil // the attack was rolled already: nothing is spent
	}
	sheet, err := s.sheetOf(ctx, r.c.tx, r.st.m.CampaignID, r.initiator)
	if err != nil {
		return err
	}
	if r.st.maneuverKey == "" {
		return r.c.takeEconomy(r.v, r.initiator.ID, attackRefusal(r.initiator, sheet))
	}
	// A table maneuver after a melee hit: the bonus action and a use, not an attack.
	r.man, err = s.checkGrappleManeuver(ctx, r.c, r.st.m.CampaignID, r.initiator, sheet, r.st.maneuverKey, r.v)
	r.usedMan = err == nil
	return err
}

// noteContestAttack records that a grapple or a shove is an attack on the target: it keeps
// a rage going (SRD 5.1, Rage: the rage ends if the turn ends without having "attacked a
// hostile creature") and gives a hider's position away ("Unseen Attackers and Targets").
func (s *Service) noteContestAttack(ctx context.Context, r *contestRun) error {
	c, initiator := r.c, r.initiator
	if oppositeSide(initiator, r.defender) {
		states, err := s.readStates(ctx, c.tx, c.enc.ID)
		if err != nil {
			return err
		}
		if hasState(states, initiator.ID, stateRage) && (!initiator.AttackedHostile || initiator.RageEndPending) {
			if err := c.q.SetCombatantRageFlags(ctx, playdb.SetCombatantRageFlagsParams{ID: initiator.ID, AttackedHostile: true, TookDamage: initiator.TookDamage}); err != nil {
				return fmt.Errorf("note the attack on a hostile creature: %w", err)
			}
		}
	}
	_, err := s.endHiding(ctx, c, initiator)
	return err
}

// resolveAttackContest picks the defender of a grapple or a shove and, unless the grapple
// came from an attack that was rolled already, spends what it costs.
func (s *Service) resolveAttackContest(ctx context.Context, r *contestRun) error {
	defender, err := findCombatant(r.cs, r.st.targetID, r.v)
	if err != nil {
		return err
	}
	r.defender = defender
	switch {
	case defender.ID == r.initiator.ID:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("a combatant cannot contest itself"))
	case defender.Defeated:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_DEFEATED, "the target is defeated")
	}
	if r.st.byAttack {
		// A grapple that came from an attack: the attack was rolled already, so nothing is
		// spent and nobody rolls.
		escapeDC := r.st.escapeDC
		r.row.Kind, r.row.EscapeDc = contestrule.KindEscapeDC, &escapeDC
		return nil
	}
	if r.st.purpose == playv1.ContestPurpose_CONTEST_PURPOSE_GRAPPLE {
		if err := s.mustHaveFreeHand(ctx, r.c, r.initiator); err != nil {
			return err
		}
	}
	if err := s.mustBeInReach(ctx, r.c, r.v, r.cs, r.initiator, defender); err != nil {
		return err
	}
	return mayAttack(r.initiator)
}

// spendContest spends what checkContestCost asked about, once nothing holds the roll.
func (s *Service) spendContest(ctx context.Context, r *contestRun) error {
	var err error
	switch {
	case r.st.purpose == playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE:
		return spendAction(ctx, r.c, r.initiator)
	case r.st.byAttack:
		return nil // the attack was rolled already: nothing is spent
	case r.usedMan:
		err = s.spendGrappleManeuver(ctx, r.c, r.initiator, r.man)
	default:
		err = spendAttack(ctx, r.c, r.initiator)
	}
	if err != nil {
		return err
	}
	return s.noteContestAttack(ctx, r)
}

// gateContestInitiator prepares the initiator's check and puts its d20 through the gate, before anything is spent: a
// Bardic Inspiration die the initiator holds, or a halfling's 1, keeps the d20 for the player's answer.
func (s *Service) gateContestInitiator(ctx context.Context, r *contestRun) (preparedCheck, gateResult, error) {
	if !r.v.master {
		if err := s.mustRollThisWay(ctx, r.c.tx, r.st.m, r.st.in.rollInput()); err != nil {
			return preparedCheck{}, gateResult{}, err
		}
	}
	p, err := s.prepareCheck(ctx, r.c, r.initiator, contestrule.SkillKeyOf(r.st.skill), r.cs)
	if err != nil {
		return preparedCheck{}, gateResult{}, err
	}
	// The Inspiration of the initiator's own character, chosen before the d20: the master never spends it (favor_spend.go).
	if p, err = s.favorOnCheck(ctx, r.c, p, r.initiatorFavor()); err != nil {
		return preparedCheck{}, gateResult{}, err
	}
	gate, err := s.gateCheck(ctx, r.c, p, checkHold{kind: heldContest, key: r.st.key, req: keptAs(r.c.warn.Keep(r.st.req)), m: r.st.m, who: r.initiator, in: r.st.in})
	return p, gate, err
}

// initiatorFavor is what the initiator's roll tells the helper about the Inspiration the request asks.
func (r *contestRun) initiatorFavor() favorAsk {
	return favorAsk{
		Want: r.st.in.spend, CharacterID: r.initiator.CharacterID, Own: ownsCharacter(r.v, r.initiator), Key: r.st.key, Kind: heldContest, Rolls: true,
	}
}

// rollContestInitiator rolls (or reads the typed dice of) the initiator's side, adds the
// maneuver die when one started the grapple, and keeps the roll on the row.
func (s *Service) rollContestInitiator(ctx context.Context, r *contestRun, p preparedCheck, gate gateResult) error {
	roll, err := s.finishCheck(ctx, r.c, r.initiator, r.cs, p, r.st.in, gate)
	if err != nil {
		return err
	}
	roll.ByMaster = r.v.master && !initiatorIsNPC(r.initiator)
	if r.usedMan {
		face, err := s.rollManeuverDie(r.man, r.st.in.inApp, r.st.maneuverFace)
		if err != nil {
			return err
		}
		addManeuverDie(&roll, r.man, face)
	}
	r.roll = &roll
	if r.row.InitiatorRoll, err = encodeRoll(roll); err != nil {
		return err
	}
	return nil
}

// instantWinner says who won a contest that nothing waits for, or "" when the defender
// still has to answer: a grapple that came from an attack is won by its initiator, and an
// escape against a fixed DC by whoever the roll puts ahead.
func (r *contestRun) instantWinner() string {
	switch {
	case r.st.byAttack:
		return contestrule.WinnerInitiator
	case r.row.Kind == contestrule.KindEscapeDC:
		if combat.MeetsEscapeDC(int(r.roll.Total), int(*r.row.EscapeDc)) {
			return contestrule.WinnerInitiator
		}
		return contestrule.WinnerDefender
	}
	return ""
}

// writeContest is the write phase: the contest row and, when nothing waits, its effect (the
// grapple or the release) and the settled state. It returns the contest, the log line and
// who won ("" while the defender has to answer).
func (s *Service) writeContest(ctx context.Context, r *contestRun) (contestID, line, winner string, err error) {
	c := r.c
	r.row.Status = contestrule.AwaitingDefender
	winner = r.instantWinner()
	if winner != "" {
		r.row.Winner = &winner
		r.row.ResolvedAt = &c.now
	}
	inserted, err := c.q.InsertContest(ctx, r.row)
	if err != nil {
		return "", "", "", fmt.Errorf("open the contest: %w", err)
	}
	if winner != "" {
		// A fixed DC settles a grapple or an escape: nothing waits, whatever settleContest says.
		_, line, err = settleContest(ctx, c, inserted, winner, r.initiator, r.defender)
		if err != nil {
			return "", "", "", err
		}
		if inserted, err = c.q.SetContestState(ctx, playdb.SetContestStateParams{EncounterID: c.enc.ID, ID: inserted.ID, Status: contestrule.Resolved, ShoveOutcome: nil, ResolvedAt: &c.now}); err != nil {
			return "", "", "", fmt.Errorf("settle the contest: %w", err)
		}
	}
	if err := touch(ctx, c); err != nil {
		return "", "", "", err
	}
	return inserted.ID, line, winner, nil
}

// rollContest is the initiator's roll: the d20 comes before anything is spent, since it may wait for a question; it says
// the question when it does. Otherwise it spends the cost of the contest and rolls.
func (s *Service) rollContest(ctx context.Context, r *contestRun) (*playv1.HeldRollOffer, error) {
	var (
		p    preparedCheck
		gate gateResult
		err  error
	)
	if r.st.byAttack {
		// Nobody rolls: the attack was rolled already, and an Inspiration has no d20 to go on. Only the master starts such a grapple, so
		// the reason is always NOT_THE_HOLDER; a player never reaches NOTHING_TO_ROLL here.
		if err := favorOnNoRoll(r.st.in.spend, ownsCharacter(r.v, r.initiator)); err != nil {
			return nil, err
		}
	} else {
		if p, gate, err = s.gateContestInitiator(ctx, r); err != nil {
			return nil, err
		}
		if gate.Held != nil {
			return s.heldCheckOffer(ctx, r.c, gate), nil
		}
	}
	if err := s.spendContest(ctx, r); err != nil {
		return nil, err
	}
	if r.st.byAttack {
		return nil, nil
	}
	return nil, s.rollContestInitiator(ctx, r, p, gate)
}

// startContestTx is the whole change of StartContest: read and validate, resolve the
// sides and what they spend, roll, write.
func (s *Service) startContestTx(ctx context.Context, c *combatTx, st contestStart, held **playv1.HeldRollOffer) (actionEvent, error) {
	r, err := s.readContestRun(ctx, c, st)
	if err != nil {
		return actionEvent{}, err
	}
	if st.purpose == playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE {
		err = s.resolveEscape(ctx, r)
	} else {
		err = s.resolveAttackContest(ctx, r)
	}
	if err != nil {
		return actionEvent{}, err
	}
	r.row.DefenderID = r.defender.ID
	if err := s.checkContestCost(ctx, r); err != nil {
		return actionEvent{}, err
	}
	if err := c.settleRules(ctx, r.initiator.ID, st.req.GetConfirmedRules()); err != nil {
		return actionEvent{}, err
	}
	// A Cutting Words can take a die off the initiator's roll: the roll waits for the windows, with
	// nothing spent (combat_cutting_checks.go).
	if held, ok, err := s.holdContestRoll(ctx, r); err != nil || ok {
		return held, err
	}
	offer, err := s.rollContest(ctx, r)
	if err != nil {
		return actionEvent{}, err
	}
	if offer != nil { // the d20 is kept for a question: nothing was spent or written
		*held = offer
		return actionEvent{}, nil
	}
	contestID, line, winner, err := s.writeContest(ctx, r)
	if err != nil {
		return actionEvent{}, err
	}
	c.characterID = &r.initiator.CharacterID
	if st.purpose != playv1.ContestPurpose_CONTEST_PURPOSE_ESCAPE { // a grapple and a shove are attacks
		if err := s.endOnAction(ctx, c, r.initiator, rules.EndsOnAttack); err != nil {
			return actionEvent{}, err
		}
	}
	made := actionEvent{
		Round: c.enc.Round, Secret: secretOf(r.initiator, r.defender), Actor: r.initiator.ID, Target: r.defender.ID,
		Contest: &contestrule.Event{ContestID: contestID, Purpose: st.purposeKey, Line: line, Waiting: winner == ""},
	}
	if r.usedMan {
		made.ManeuverSpent = []string{r.man.Resource}
	}
	return made, nil
}

// StartContest implements playv1connect.ContestServiceHandler.
func (s *Service) StartContest(
	ctx context.Context,
	req *connect.Request[playv1.StartContestRequest],
) (*connect.Response[playv1.StartContestResponse], error) {
	if err := refuseConfirmed(ctx, req.Msg); err != nil {
		return nil, err
	}
	// The member first, so a stranger or a pending member gets not_found (from authz) before any id is parsed.
	m, err := heldMember(ctx, req.Msg.GetCampaignId()) // a held roll's answer runs this again as the roller
	if err != nil {
		return nil, err
	}
	return s.startContest(ctx, m, req.Msg)
}

// startContest is StartContest as a member: also what the replay of a held roll runs.
func (s *Service) startContest(ctx context.Context, m authz.Membership, msg *playv1.StartContestRequest) (*connect.Response[playv1.StartContestResponse], error) {
	st, err := parseContestStart(m, msg)
	if err != nil {
		return nil, err
	}
	var (
		made actionEvent
		held *playv1.HeldRollOffer
	)
	res, err := s.write(ctx, combatWrite{m: st.m, key: st.key, hash: idem.Hash(msg), kind: eventContestStarted, encounterID: st.encID, sameHeld: retryOfHeld(msg)}, func(c *combatTx) (any, error) {
		made, held = actionEvent{}, nil
		var err error
		if made, err = s.startContestTx(ctx, c, st, &held); err != nil {
			return nil, err
		}
		if held != nil { // the d20 is kept for a question: only the held roll is written
			return nil, nil
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "start a contest", err)
	}
	if held != nil {
		enc, err := s.finish(ctx, st.m, res, s.changed(st.m.CampaignID))
		if err != nil {
			return nil, err
		}
		return connect.NewResponse(&playv1.StartContestResponse{Encounter: enc, HeldRollOffer: held}), nil
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read the contest", err)
	}
	return contestResponse(ctx, s, st.m, res, ev, func(out *playv1.Encounter, view *playv1.ContestView) *playv1.StartContestResponse {
		return &playv1.StartContestResponse{Encounter: out, Contest: view}
	})
}
