package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/moving"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// pushPlan is where a shove's push would send the target, and whether the square is free.
type pushPlan struct {
	// has says there is a square to push to (a map, both on it).
	has bool
	to  grid.Square
	// blocked says the square is not free as the viewer knows the map and the creatures;
	// why says by what.
	blocked bool
	why     playv1.ShoveBlockedReason
	// reallyBlocked says it is not free at all, whatever the viewer knows.
	reallyBlocked bool
}

// pushPlanOf works out the push of a shove from the shover to the target: 5 feet straight
// away from the shover, along the gap between their spaces, free when the target's whole space
// there is on the grid, not on a wall or a column and not held by another creature. A player is told only what they know of the map and
// see of the creatures (RN-10): a push that really is blocked by something they do not
// see is offered and does not move the target. A rider is never pushed: its mount holds its square.
// mounts is the combatants whose mounts count for the shover's controller: the direction is measured from that space.
func (s *Service) pushPlanOf(terrain, plan grid.Terrain, enc playdb.Encounter, cs, mounts []playdb.Combatant, shover, target playdb.Combatant, v combatViewer) pushPlan {
	if isTheatre(enc) || !placed(shover) || !placed(target) {
		return pushPlan{}
	}
	dc, dr := grid.Gap(spaceOf(mounts, shover), spaceOf(cs, target))
	col, row := combat.PushStep(int(*target.GridCol)-dc, int(*target.GridRow)-dr, int(*target.GridCol), int(*target.GridRow))
	to := grid.Square{Col: col, Row: row}
	out := pushPlan{has: true, to: to}
	if mount := ridingOn(cs, target); mount != nil {
		return riderPushPlan(out, v, *mount)
	}
	return pushBlocks(terrain, plan, cs, target, v, out)
}

// pushBlocks says what holds the space a push would send the target to, as the viewer knows the map and the creatures.
func pushBlocks(terrain, plan grid.Terrain, cs []playdb.Combatant, target playdb.Combatant, v combatViewer, out pushPlan) pushPlan {
	from := squareOfCombatant(target)
	dest := spaceOf(cs, target).MoveTo(out.to)
	mover := moverOf(target)
	mover.Side = dest.Side
	wallIn := func(t grid.Terrain) bool {
		mv := t.Move(from, out.to, grid.OccupantMap{}, mover) // one square is shoved onto a shut door too
		return mv.Blocked || dest.Side > 1 && moving.Bars(mv, t.Held(dest.MoveTo(from)))
	}
	switch {
	case wallIn(plan):
		out.blocked, out.why = true, playv1.ShoveBlockedReason_SHOVE_BLOCKED_REASON_WALL
	case squareTaken(coverPool(cs, v), target, dest):
		out.blocked, out.why = true, playv1.ShoveBlockedReason_SHOVE_BLOCKED_REASON_CREATURE
	}
	out.reallyBlocked = out.blocked || wallIn(terrain) || squareTaken(cs, target, dest)
	return out
}

// riderPushPlan is the push of a rider: it sits on its mount's square and is not pushed off it, so the shove can knock it prone and
// not push it. A viewer who does not see the mount is offered the push, which then stays, as for any blocker they do not see (RN-10).
func riderPushPlan(out pushPlan, v combatViewer, mount playdb.Combatant) pushPlan {
	out.reallyBlocked = true
	if v.sees(mount) {
		out.blocked, out.why = true, playv1.ShoveBlockedReason_SHOVE_BLOCKED_REASON_CREATURE
	}
	return out
}

// shoveChoiceReq is a ResolveShove request read and checked.
type shoveChoiceReq struct {
	m         authz.Membership
	key       string
	encID     string
	contestID string
	outcome   playv1.ShoveOutcome
}

// parseShoveChoice is the first phase of ResolveShove: read and validate the request, the
// member first, so a stranger or a pending member gets not_found (from authz) before any id is parsed.
func parseShoveChoice(ctx context.Context, msg *playv1.ResolveShoveRequest) (shoveChoiceReq, error) {
	m, key, encID, err := memberCall(ctx, msg.GetCampaignId(), msg.GetIdempotencyKey(), msg.GetEncounterId())
	if err != nil {
		return shoveChoiceReq{}, err
	}
	contestID, err := parseCombatID(msg.GetContestId(), "contest")
	if err != nil {
		return shoveChoiceReq{}, err
	}
	outcome := msg.GetOutcome()
	if outcome == playv1.ShoveOutcome_SHOVE_OUTCOME_UNSPECIFIED {
		return shoveChoiceReq{}, connect.NewError(connect.CodeInvalidArgument, errors.New("outcome must be PRONE, PUSH or STAYS"))
	}
	return shoveChoiceReq{m: m, key: key, encID: encID, contestID: contestID, outcome: outcome}, nil
}

// shoveRun is what one ResolveShove transaction knows as it goes: the request, the combat as
// read, the shove, its sides and where the push would send the target.
type shoveRun struct {
	req    shoveChoiceReq
	c      *combatTx
	row    playdb.CombatContest
	shover playdb.Combatant
	target playdb.Combatant
	push   pushPlan
}

// readShoveRun is the read-and-validate phase of the transaction: the combat runs, the shove
// is the caller's to resolve and waits for its winner, and the push is worked out as the
// caller knows the map.
func (s *Service) readShoveRun(ctx context.Context, c *combatTx, req shoveChoiceReq) (*shoveRun, error) {
	if err := mustBeRunning(c); err != nil {
		return nil, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	v := c.viewer(req.m, cs)
	row, err := c.q.GetContest(ctx, playdb.GetContestParams{EncounterID: c.enc.ID, ID: req.contestID})
	if err != nil {
		return nil, contestNotFound(err)
	}
	shover, target, err := sidesOfContest(cs, row, v, false, "only the one that won the shove or the master may do this")
	if err != nil {
		return nil, err
	}
	if row.Status != contestrule.AwaitingOutcome || row.Purpose != contestrule.PurposeShove {
		return nil, errNotAwaiting()
	}
	terrain, err := s.terrainOf(ctx, c.tx, req.m.CampaignID, c.enc)
	if err != nil {
		return nil, err
	}
	known, err := c.sight.knownTerrain(ctx, c.tx, v)
	if err != nil {
		return nil, err
	}
	push := s.pushPlanOf(terrain, planOn(v, terrain, known), c.enc, cs, c.controllerPool(cs, shover), shover, target, v)
	return &shoveRun{req: req, c: c, row: row, shover: shover, target: target, push: push}, nil
}

// shoveKnocksProne is the outcome PRONE: the target falls.
func shoveKnocksProne(ctx context.Context, r *shoveRun) (stored, line string, err error) {
	if immune, err := r.c.immuneToCondition(ctx, r.target, contestrule.CondProne); err != nil || immune {
		return contestrule.ShoveStays, contestrule.LineShoveStays, err // a target that cannot be knocked prone stays on its feet
	}
	if err := writeConditions(ctx, r.c, new(r.target), contestrule.WithCondition(r.target.Conditions, contestrule.CondProne), []string{contestrule.CondProne}, nil); err != nil {
		return contestrule.ShoveProne, contestrule.LineShoveProne, err
	}
	if !slices.Contains(r.target.Conditions, contestrule.CondProne) { // a rider knocked prone owes a save (combat_mount_save.go)
		return contestrule.ShoveProne, contestrule.LineShoveProne, r.c.svc.riderProne(ctx, r.c, r.target.ID)
	}
	return contestrule.ShoveProne, contestrule.LineShoveProne, nil
}

// shovePushes is the outcome PUSH: the target goes to the square behind it, unless something
// the shover does not see holds the square (then it stays, and the line says so).
func shovePushes(ctx context.Context, r *shoveRun) (stored, line string, err error) {
	push := r.push
	if push.blocked {
		return "", "", errContest(playv1.ContestBlockedReason_CONTEST_BLOCKED_REASON_PUSH_BLOCKED, "the square behind the target is blocked")
	}
	if !push.has {
		return contestrule.ShovePush, contestrule.LineShovePushed, nil
	}
	if push.reallyBlocked {
		return contestrule.ShoveStays, contestrule.LineShoveStays, nil
	}
	if err := r.c.q.SetCombatantPlace(ctx, playdb.SetCombatantPlaceParams{
		ID: r.target.ID, GridCol: new(clamp32(push.to.Col, 0, math.MaxInt32)), GridRow: new(clamp32(push.to.Row, 0, math.MaxInt32)), CoverMark: "none",
	}); err != nil {
		return "", "", fmt.Errorf("push the target: %w", err)
	}
	if err := carryRider(ctx, r.c.q, r.target.ID); err != nil {
		return "", "", err
	}
	if err := r.c.svc.mountPushed(ctx, r.c, r.target.ID); err != nil { // a mount that carries a rider owes it a save (combat_mount_save.go)
		return "", "", err
	}
	from := squareOfCombatant(r.target)
	if err := r.c.svc.zonesAfterSteps(ctx, r.c, zoneStep{Who: r.target.ID, From: &from, Path: []grid.Square{push.to}, Travels: true}); err != nil {
		return "", "", err
	}
	return contestrule.ShovePush, contestrule.LineShovePushed, nil
}

// shoveStaysPut is the outcome STAYS: for a push that is blocked, the target keeps its place.
func shoveStaysPut(_ context.Context, r *shoveRun) (stored, line string, err error) {
	if !r.push.has || !r.push.reallyBlocked {
		return "", "", connect.NewError(connect.CodeInvalidArgument, errors.New("outcome STAYS is for a push that is blocked"))
	}
	return contestrule.ShoveStays, contestrule.LineShoveStays, nil
}

// shoveOutcomes say what each outcome writes and what the stored outcome and the log line
// are.
var shoveOutcomes = map[playv1.ShoveOutcome]func(context.Context, *shoveRun) (string, string, error){
	playv1.ShoveOutcome_SHOVE_OUTCOME_PRONE: shoveKnocksProne,
	playv1.ShoveOutcome_SHOVE_OUTCOME_PUSH:  shovePushes,
	playv1.ShoveOutcome_SHOVE_OUTCOME_STAYS: shoveStaysPut,
}

// resolveShoveTx is the whole change of ResolveShove: read and validate, apply the outcome,
// settle the shove, write the event.
func (s *Service) resolveShoveTx(ctx context.Context, c *combatTx, req shoveChoiceReq) (actionEvent, error) {
	r, err := s.readShoveRun(ctx, c, req)
	if err != nil {
		return actionEvent{}, err
	}
	var stored, line string
	if apply, ok := shoveOutcomes[req.outcome]; ok {
		if stored, line, err = apply(ctx, r); err != nil {
			return actionEvent{}, err
		}
	}
	if _, err := c.q.SetContestState(ctx, playdb.SetContestStateParams{EncounterID: c.enc.ID, ID: r.row.ID, Status: contestrule.Resolved, ShoveOutcome: &stored, ResolvedAt: &c.now}); err != nil {
		return actionEvent{}, fmt.Errorf("settle the shove: %w", err)
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	c.characterID = &r.shover.CharacterID
	return actionEvent{
		Round: c.enc.Round, Secret: secretOf(r.shover, r.target), Actor: r.shover.ID, Target: r.target.ID,
		Contest: &contestrule.Event{ContestID: r.row.ID, Purpose: contestrule.PurposeShove, Line: line},
	}, nil
}

// ResolveShove implements playv1connect.ContestServiceHandler.
func (s *Service) ResolveShove(
	ctx context.Context,
	req *connect.Request[playv1.ResolveShoveRequest],
) (*connect.Response[playv1.ResolveShoveResponse], error) {
	choice, err := parseShoveChoice(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var made actionEvent
	res, err := s.write(ctx, combatWrite{m: choice.m, key: choice.key, hash: idem.Hash(req.Msg), kind: eventShoveResolved, encounterID: choice.encID}, func(c *combatTx) (any, error) {
		made = actionEvent{}
		var err error
		if made, err = s.resolveShoveTx(ctx, c, choice); err != nil {
			return nil, err
		}
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "resolve a shove", err)
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read the shove", err)
	}
	return contestResponse(ctx, s, choice.m, res, ev, func(out *playv1.Encounter, view *playv1.ContestView) *playv1.ResolveShoveResponse {
		return &playv1.ResolveShoveResponse{Encounter: out, Contest: view}
	})
}
