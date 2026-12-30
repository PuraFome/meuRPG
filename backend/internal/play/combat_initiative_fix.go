package play

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/latejoin"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seat"
)

// The master corrects an initiative in a running combat (#1668). A total that would take a combatant across the turn
// waits on its row (initiative_next) until the round changes, so nobody acts twice or never.

const eventInitiativeCorrected = "initiative_corrected"

// The totals a correction takes.
const (
	minCorrectedTotal = 1
	maxCorrectedTotal = 99
)

// movedWith are the combatants the correction of target moves: itself, or the creatures of its summon.
func movedWith(cs []playdb.Combatant, target playdb.Combatant) map[string]bool {
	out := map[string]bool{target.ID: true}
	for _, o := range cs {
		if isCreature(target) && target.SummonGroupID != nil && isCreature(o) && conv.OrZero(o.SummonGroupID) == *target.SummonGroupID {
			out[o.ID] = true
		}
	}
	return out
}

// corrected is o with the total in force, last among those tied with it. A ridden mount keeps it for when the ride ends.
func corrected(o playdb.Combatant, total int32) playdb.Combatant {
	o.InitiativeNext, o.InitiativeCorrected, o.InitiativeFace = nil, new(true), nil
	o.OrderIndex += maxCombatants
	var p priorInit
	if json.Unmarshal(o.MountPriorInit, &p) != nil { // not ridden
		o.Initiative, o.TieOrdered = &total, false
		return o
	}
	p.Initiative, p.Face, p.Tie, p.After = &total, nil, false, ""
	o.MountPriorInit, _ = json.Marshal(p) // numbers and an id: it cannot fail
	return o
}

// withTotals is the order with the totals of totalOf in force (nil: none), the commanded creatures following their
// owners and the controlled mounts their riders.
func withTotals(cs []playdb.Combatant, totalOf func(playdb.Combatant) *int32) []playdb.Combatant {
	out := slices.Clone(cs)
	for i, o := range out {
		if total := totalOf(o); total != nil {
			out[i] = corrected(o, *total)
		}
	}
	for i, o := range out {
		if at := seat.Owner(out, seatOf, seatOf(o)); at >= 0 {
			out[i] = following(o, out[at])
		}
	}
	for i, o := range out {
		if rider := riderJoined(out, o); rider != nil {
			out[i] = following(o, *rider)
		}
	}
	out = orderCombatants(out)
	for i := range out {
		out[i].OrderIndex = int32(i) // at most 40
	}
	return out
}

// following is o with the initiative of the one it follows.
func following(o, lead playdb.Combatant) playdb.Combatant {
	o.Initiative, o.InitiativeFace, o.InitiativeBonus, o.TieOrdered = lead.Initiative, lead.InitiativeFace, lead.InitiativeBonus, lead.TieOrdered
	return o
}

// waitsForRound says a combatant has a total waiting for the round to change.
func waitsForRound(o playdb.Combatant) bool { return o.InitiativeNext != nil }

// nextRound is the order of the next round: the waiting totals in force.
func nextRound(cs []playdb.Combatant) []playdb.Combatant {
	if !slices.ContainsFunc(cs, waitsForRound) {
		return cs
	}
	return withTotals(cs, func(o playdb.Combatant) *int32 { return o.InitiativeNext })
}

// correctedOrder is the combat after the master corrects the total of id, and whether the total waits for the round:
// it is worth at once when the combatant stays on its side of the turn. The total it has takes a waiting one back.
func correctedOrder(cs []playdb.Combatant, id string, total int32) (after []playdb.Combatant, waits bool) {
	target, _ := combatantByID(cs, id)
	moved := movedWith(cs, target)
	if total == conv.OrZero(target.Initiative) {
		return takenBack(cs, moved), false
	}
	now := withTotals(cs, func(o playdb.Combatant) *int32 {
		if !moved[o.ID] {
			return nil
		}
		return &total
	})
	mine, turn, _ := latejoin.InTurns(groupRuns(cs), id, inTurnsRow)
	newMine, newTurn, _ := latejoin.InTurns(groupRuns(now), id, inTurnsRow)
	if turn < 0 || mine != turn && cmp.Compare(mine, turn) == cmp.Compare(newMine, newTurn) {
		return now, false
	}
	after = slices.Clone(cs)
	for i := range after {
		if moved[after[i].ID] {
			after[i].InitiativeNext, after[i].InitiativeCorrected = &total, new(true)
		}
	}
	return after, true
}

// takenBack is cs with no total waiting on the moved ones. One whose d20 the row still has was never corrected.
func takenBack(cs []playdb.Combatant, moved map[string]bool) []playdb.Combatant {
	out := slices.Clone(cs)
	for i, o := range out {
		if !moved[o.ID] || o.InitiativeNext == nil {
			continue
		}
		out[i].InitiativeNext, out[i].InitiativeCorrected = nil, nil
		if o.InitiativeFace == nil {
			out[i].InitiativeCorrected = new(false)
		}
	}
	return out
}

// saveTotals writes the initiative columns of every combatant of after, which is in order.
func saveTotals(ctx context.Context, c *combatTx, after []playdb.Combatant) error {
	for i, o := range after {
		if err := c.q.SetCombatantTotal(ctx, playdb.SetCombatantTotalParams{
			ID: o.ID, Initiative: o.Initiative, InitiativeFace: o.InitiativeFace, InitiativeBonus: o.InitiativeBonus, TieOrdered: o.TieOrdered,
			OrderIndex: int32(i), MountPriorInit: o.MountPriorInit, InitiativeNext: o.InitiativeNext, InitiativeCorrected: o.InitiativeCorrected,
		}); err != nil {
			return fmt.Errorf("save the corrected initiative: %w", err)
		}
	}
	return nil
}

// saveNextRound puts the waiting totals in force, as the round changes.
func saveNextRound(ctx context.Context, c *combatTx) error {
	cs, err := listCombatants(ctx, c)
	if err != nil || !slices.ContainsFunc(cs, waitsForRound) {
		return err
	}
	return saveTotals(ctx, c, nextRound(cs))
}

// mayCorrect says whether the combatant takes a correction of its own.
func mayCorrect(cs []playdb.Combatant, o playdb.Combatant) error {
	switch {
	case o.ActsOnOwnerBonus || riderJoined(cs, o) != nil:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("the combatant follows another's initiative"))
	case o.Defeated:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("a defeated combatant has no turn"))
	case o.Initiative == nil:
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_INITIATIVE_MISSING, "the combatant has no initiative yet")
	}
	return nil
}

// changeOfTotal is what the total does to the one of the target.
func changeOfTotal(target playdb.Combatant, total int32) playv1.InitiativeCorrection_Change {
	switch {
	case total == conv.OrZero(target.Initiative) && target.InitiativeNext != nil:
		return playv1.InitiativeCorrection_CHANGE_TAKES_BACK
	case total == conv.OrZero(target.Initiative):
		return playv1.InitiativeCorrection_CHANGE_SAME
	case target.InitiativeNext != nil && total == *target.InitiativeNext:
		return playv1.InitiativeCorrection_CHANGE_SAME_AS_WAITING
	}
	return playv1.InitiativeCorrection_CHANGE_CORRECTS
}

// cameThisRound says the target's first turn is not of this round, or it came into the fight in it: it has not acted.
func cameThisRound(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant) (bool, error) {
	marks, err := firstTurnMarks(ctx, c.q, c.enc, cs)
	if err != nil {
		return false, err
	}
	if (&encounterData{enc: c.enc, cs: cs, marks: marks}).firstTurn(target.ID) == playv1.FirstTurn_FIRST_TURN_NEXT_ROUND {
		return true, nil
	}
	began, err := c.q.RoundStartedAt(ctx, playdb.RoundStartedAtParams{EncounterID: &c.enc.ID, Round: strconv.Itoa(int(c.enc.Round))})
	if err != nil {
		return false, fmt.Errorf("find when the round began: %w", err)
	}
	return len(began) > 0 && !target.CreatedAt.Before(began[0]), nil
}

// correctionOf is what the correction of the target to total does, and the combatants as it leaves them.
func correctionOf(ctx context.Context, c *combatTx, cs []playdb.Combatant, target playdb.Combatant, total int32) (*playv1.InitiativeCorrection, []playdb.Combatant, error) {
	fresh, err := cameThisRound(ctx, c, cs, target)
	if err != nil {
		return nil, nil, err
	}
	after, waits := correctedOrder(cs, target.ID, total)
	mine, turn, _ := latejoin.InTurns(groupRuns(cs), target.ID, inTurnsRow)
	onNow := inTurn(c.enc, target)
	out := &playv1.InitiativeCorrection{Change: changeOfTotal(target, total), Acted: mine < turn && !fresh, FirstNextRound: fresh && !onNow && mine <= turn}
	shown := after
	if waits {
		shown = nextRound(after)
		out.FromRound = c.enc.Round + 1
		switch {
		case onNow:
			out.Reason = playv1.InitiativeCorrection_REASON_ON_TURN
		case out.Acted:
			out.Reason = playv1.InitiativeCorrection_REASON_ACTED
		case mine > turn:
			out.Reason = playv1.InitiativeCorrection_REASON_PLACE_PASSED
		}
	}
	placeIn(out, shown, movedWith(cs, target), target.ID)
	return out, after, nil
}

// placeIn says where id stands in the order cs: between whom, with whom it shares the total and how many move.
func placeIn(out *playv1.InitiativeCorrection, cs []playdb.Combatant, moved map[string]bool, id string) {
	at := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == id })
	stands := func(o playdb.Combatant) bool {
		follows := o.ActsOnOwnerBonus && seat.Owner(cs, seatOf, seatOf(o)) >= 0 || riderJoined(cs, o) != nil
		return !follows && !moved[o.ID]
	}
	for i, o := range cs {
		if moved[o.ID] && !o.Defeated {
			out.Together++
		}
		switch {
		case !stands(o):
			continue
		case i < at:
			out.AfterId = o.ID
		case out.BeforeId == "":
			out.BeforeId = o.ID
		}
		if !o.Defeated && conv.OrZero(o.Initiative) == conv.OrZero(cs[at].Initiative) {
			out.SharesIds = append(out.SharesIds, o.ID)
		}
	}
}

// correctionCall is what CorrectInitiative reads from its request, checked.
type correctionCall struct {
	m           authz.Membership
	key         string
	encounterID string
	combatantID string
	msg         *playv1.CorrectInitiativeRequest
}

func readCorrectionCall(ctx context.Context, req *playv1.CorrectInitiativeRequest) (correctionCall, error) {
	call := correctionCall{msg: req}
	var err error
	if call.m, call.key, call.encounterID, err = masterCall(ctx, req.GetCampaignId(), req.GetIdempotencyKey(), req.GetEncounterId()); err != nil {
		return call, err
	}
	if call.combatantID, err = parseCombatID(req.GetCombatantId(), "combatant"); err != nil {
		return call, err
	}
	if req.Total != nil && (req.GetTotal() < minCorrectedTotal || req.GetTotal() > maxCorrectedTotal) {
		return call, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("total must be %d to %d", minCorrectedTotal, maxCorrectedTotal))
	}
	return call, nil
}

// correctionTold is who hears of a correction.
type correctionTold struct {
	answer *playv1.InitiativeCorrection
	// quiet: the hint of the change is the master's alone; npc: so is the line of the log.
	quiet, npc bool
}

// CorrectInitiative implements playv1connect.CombatServiceHandler.
func (s *Service) CorrectInitiative(
	ctx context.Context,
	req *connect.Request[playv1.CorrectInitiativeRequest],
) (*connect.Response[playv1.CorrectInitiativeResponse], error) {
	call, err := readCorrectionCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	var told correctionTold
	res, err := s.write(ctx, combatWrite{m: call.m, key: call.key, hash: idem.Hash(req.Msg), kind: eventInitiativeCorrected, encounterID: call.encounterID}, func(c *combatTx) (any, error) {
		return correctionWrite(ctx, c, call, &told)
	})
	if err != nil {
		return nil, s.dbError(ctx, "correct an initiative", err)
	}
	if req.Msg.GetDryRun() {
		return connect.NewResponse(&playv1.CorrectInitiativeResponse{Correction: told.answer}), nil
	}
	out, err := s.finish(ctx, call.m, res, func(ctx context.Context, d *encounterData) {
		if told.quiet {
			s.publishEncounterChangedToMaster(ctx, call.m.CampaignID, d.enc)
		} else {
			s.publishEncounterChanged(ctx, call.m.CampaignID, d.enc)
		}
		s.publishLogChanged(ctx, call.m.CampaignID, d.enc.ID, !told.npc)
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.CorrectInitiativeResponse{Encounter: out, Correction: told.answer}), nil
}

// correctionWrite is the transaction of CorrectInitiative. A dry run answers no event: nothing is written.
func correctionWrite(ctx context.Context, c *combatTx, call correctionCall, told *correctionTold) (any, error) {
	if err := mustBeRunning(c); err != nil {
		return nil, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	target, err := findCombatant(cs, call.combatantID, viewerOf(call.m))
	if err != nil {
		return nil, err
	}
	if err := mayCorrect(cs, target); err != nil {
		return nil, err
	}
	req, total := call.msg, call.msg.GetTotal()
	if req.Total == nil { // takes a waiting correction back
		if target.InitiativeNext == nil {
			return nil, connect.NewError(connect.CodeAborted, errors.New("no correction waits"))
		}
		total = *target.Initiative
	}
	answer, after, err := correctionOf(ctx, c, cs, target, total)
	if err != nil {
		return nil, err
	}
	told.answer = answer
	if req.GetDryRun() {
		return nil, nil
	}
	if err := mayWriteCorrection(req, answer); err != nil {
		return nil, err
	}
	if err := saveTotals(ctx, c, after); err != nil {
		return nil, err
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	c.characterID = &target.CharacterID
	ev := correctionEvent(c.enc.Round, cs, target, total, answer)
	told.npc = ev.Secret
	told.quiet = target.Hidden || told.npc && (ev.Corrected.Round > 0 || ev.Corrected.TakenBack)
	return ev, nil
}

// mayWriteCorrection checks that the write is the one the master confirmed and that it changes something.
func mayWriteCorrection(req *playv1.CorrectInitiativeRequest, answer *playv1.InitiativeCorrection) error {
	if req.Total == nil {
		return nil
	}
	if !proto.Equal(answer, req.GetExpected()) {
		return connect.NewError(connect.CodeAborted, errors.New("the correction does something else now: look again"))
	}
	switch answer.GetChange() {
	case playv1.InitiativeCorrection_CHANGE_SAME, playv1.InitiativeCorrection_CHANGE_SAME_AS_WAITING:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("the combatant has this total already"))
	}
	return nil
}

// correctionEvent is what the correction writes; cs are the combatants as they were, for the undo.
func correctionEvent(round int32, cs []playdb.Combatant, target playdb.Combatant, total int32, answer *playv1.InitiativeCorrection) actionEvent {
	line := &latejoin.Correction{From: *target.Initiative, To: total, Round: answer.GetFromRound(), Together: answer.GetTogether()}
	if answer.GetChange() == playv1.InitiativeCorrection_CHANGE_TAKES_BACK {
		line.To, line.TakenBack = *target.InitiativeNext, true // the total that waited
	}
	return actionEvent{
		Round: round, Actor: target.ID, Secret: target.Kind == kindNPC,
		Kept: latejoin.Kept{LateRoll: &latejoin.Roll{Rows: initiativeRows(cs)}, Corrected: line},
	}
}

// initiativeState puts on p, the copy of c its player or the master reads, where its first turn and its correction
// stand. A corrected total has no d20 behind it, so none is shown.
func (d *encounterData) initiativeState(p *playv1.Combatant, c playdb.Combatant, master bool) {
	p.FirstTurn = d.firstTurn(c.ID)
	said := c
	rider := riderJoined(d.cs, c)
	if rider != nil {
		said = *rider
	}
	if said.InitiativeCorrected != nil {
		p.InitiativeFace, p.InitiativeTreatedAs, p.InitiativeTreatedAsSource = nil, nil, ""
	}
	p.InitiativeCorrected = conv.OrZero(c.InitiativeCorrected)
	if c.InitiativeNext != nil && rider == nil {
		p.InitiativeNext, p.InitiativeNextRound, p.InitiativeCorrected = c.InitiativeNext, d.enc.Round+1, true
	}
	p.CanCorrectInitiative = master && d.enc.Status == statusActive && mayCorrect(d.cs, c) == nil
}
