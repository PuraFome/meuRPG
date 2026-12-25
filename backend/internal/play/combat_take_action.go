package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The standard and feature actions that only spend the economy and a use (TakeAction).
// TakeAction reads the request, runs the transaction on a takeActionFlow, which checks and writes in the
// order the golden of combat_take_action_golden_test.go pins (the reads, the dice, the writes), and
// answers from what the transaction left in a takeActionOut. Each kind of action (a standard action, a
// feature's, one of the feature kinds with its own effect) is a function behind a dispatch.

// The standard actions with an effect on the turn of their own.
const (
	actionDodge     = "standard:dodge"
	actionDash      = "standard:dash"
	actionDisengage = "standard:disengage"
)

// The standard actions that are not taken through TakeAction.
const (
	standardAttack = "standard:attack"
	standardCast   = "standard:cast-a-spell"
)

// takeActionCall is what TakeAction reads from its request, checked.
type takeActionCall struct {
	key, encounterID, combatantID string
	actionKey                     string
	// in and rolled are the roll the request carries, for the actions that roll (Second Wind).
	in     rollInput
	rolled bool
	// useExtra says the action uses the extra action Haste gives (SRD 5.1, Haste).
	useExtra bool
	// confirmed are the rules the master confirms going past (#1257).
	confirmed []playv1.MasterRule
	// frenzy says the rage is a frenzy (SRD 5.1, Path of the Berserker).
	frenzy bool
	// preserveLife is who Preserve Life restores and by how much.
	preserveLife []preserveHeal
	// endState says the card is a state's and the player ends it (rules.Action.State).
	endState bool
	// spend is the number of points the player picked for an action that lets them choose (0: the least), and
	// healTarget the ally a healing action goes to ("": the actor).
	spend      int32
	healTarget string
}

// readTakeActionCall reads the request, in the order the answers are given: the ids, the action, the roll.
func readTakeActionCall(req *playv1.TakeActionRequest) (takeActionCall, error) {
	var call takeActionCall
	var err error
	if call.key, call.encounterID, err = parseCall(req.GetIdempotencyKey(), req.GetEncounterId()); err != nil {
		return call, err
	}
	if call.combatantID, err = parseCombatID(req.GetCombatantId(), "combatant"); err != nil {
		return call, err
	}
	call.actionKey, call.confirmed = req.GetActionKey(), req.GetConfirmedRules()
	if call.actionKey == standardAttack || call.actionKey == standardCast {
		return call, connect.NewError(connect.CodeInvalidArgument, errors.New("an attack is rolled with RollAttack, and a spell is cast with CastSpell"))
	}
	if call.in, call.rolled, err = readTakeActionRoll(req); err != nil {
		return call, err
	}
	call.useExtra, call.frenzy, call.endState = req.GetUseExtraAction(), req.GetFrenzy(), req.GetEndState()
	call.spend = req.GetSpend()
	if call.healTarget = req.GetHealTargetCombatantId(); call.healTarget != "" {
		if call.healTarget, err = parseCombatID(call.healTarget, "heal target"); err != nil {
			return call, err
		}
	}
	if call.actionKey == preserveLifeAction {
		call.preserveLife, err = readPreserveLife(req)
	}
	return call, err
}

// readTakeActionRoll reads the roll of the request: the app's, a typed sum, or none.
func readTakeActionRoll(req *playv1.TakeActionRequest) (in rollInput, rolled bool, err error) {
	switch roll := req.GetRoll().(type) {
	case *playv1.TakeActionRequest_RollInApp:
		if !roll.RollInApp {
			return in, false, connect.NewError(connect.CodeInvalidArgument, errors.New("roll_in_app must be true"))
		}
		in.inApp, rolled = true, true
	case *playv1.TakeActionRequest_TypedSum:
		in.typed, rolled = int(roll.TypedSum), true
	}
	return in, rolled, nil
}

// takeActionOut is what the transaction of an action leaves for its answer.
type takeActionOut struct {
	made actionEvent
	// vitals are the vitals of the resource spent, or of the hit points healed.
	vitals *playv1.CharacterVitals
	// extra are the vitals of the ally a healing action went to.
	extra []*playv1.CharacterVitals
	// v is the viewer of the answer.
	v combatViewer
}

// TakeAction implements playv1connect.CombatServiceHandler.
func (s *Service) TakeAction(
	ctx context.Context,
	req *connect.Request[playv1.TakeActionRequest],
) (*connect.Response[playv1.TakeActionResponse], error) {
	if err := refuseConfirmed(ctx, req.Msg); err != nil {
		return nil, err
	}
	m, err := authz.RequireCampaignMember(ctx, req.Msg.GetCampaignId())
	if err != nil {
		return nil, err
	}
	call, err := readTakeActionCall(req.Msg)
	if err != nil {
		return nil, err
	}
	out := &takeActionOut{v: viewerOf(heldViewer(ctx, m))}
	res, err := s.write(ctx, combatWrite{m: m, key: call.key, hash: idem.Hash(req.Msg), kind: eventActionTaken, encounterID: call.encounterID}, func(c *combatTx) (any, error) {
		return newTakeActionFlow(s, c, m, call, out).run(ctx)
	})
	if err != nil {
		return nil, s.dbError(ctx, "take an action", err)
	}
	return s.takeActionResponse(ctx, m, res, out)
}

// takeActionResponse answers from what the transaction left: the encounter as the caller sees it, and the
// roll and the hit points of an action that heals.
func (s *Service) takeActionResponse(ctx context.Context, m authz.Membership, res combatResult, out *takeActionOut) (*connect.Response[playv1.TakeActionResponse], error) {
	ev, err := resultEvent(res, out.made)
	if err != nil {
		return nil, s.dbError(ctx, "read the action", err)
	}
	if ev.Channel != nil { // a replay never ran the closure: the fog filter of the saves still holds
		if out.v, err = s.viewerAfter(ctx, m, res, out.v); err != nil {
			return nil, s.dbError(ctx, "work out what the player sees", err)
		}
	}
	enc, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !ev.Secret)
		s.publishVitals(ctx, m.CampaignID, out.vitals)
		for _, v := range out.extra {
			s.publishVitals(ctx, m.CampaignID, v)
		}
	})
	if err != nil {
		return nil, err
	}
	resp := &playv1.TakeActionResponse{Encounter: enc}
	if ev.Heal {
		if ev.DiceCount > 0 {
			resp.Roll = diceRoll(ev.DiceCount, ev.DiceSides, ev.Faces, ev.Modifier, ev.Total, ev.Physical)
		}
		resp.Healed = &ev.Amount
	}
	if ev.PointsSpent > 0 {
		resp.Spent = &ev.PointsSpent
	}
	if ev.TempTried {
		resp.TempHpGained = &ev.TempGained
	}
	if ev.Channel != nil {
		reads, err := s.channelReadBy(ctx, res, out.v, ev)
		if err != nil {
			return nil, err
		}
		resp.ChannelDivinity = channelProto(ev.Channel, reads)
	}
	return connect.NewResponse(resp), nil
}

// channelReadBy is the reader of the answer's Channel Divinity result: at the call, the one of the viewer's sight (atTheCall);
// on a retry, as the line reads it (laterTurnReader).
func (s *Service) channelReadBy(ctx context.Context, res combatResult, v combatViewer, ev actionEvent) (channelReader, error) {
	cs, err := s.queries.ListCombatants(ctx, res.encounterID)
	if err != nil {
		return channelReader{}, s.dbError(ctx, "list the combatants", err)
	}
	byID := make(map[string]playdb.Combatant, len(cs))
	for _, c := range cs {
		byID[c.ID] = c
	}
	if res.repeated {
		enc, err := s.queries.GetEncounterInSession(ctx, playdb.GetEncounterInSessionParams{GameSessionID: res.session.ID, ID: res.encounterID})
		if err != nil {
			return channelReader{}, s.dbError(ctx, "find the encounter", err)
		}
		return laterTurnReader(v, byID, ev.Channel, ev.CoverUsers, enc.MapID != nil), nil
	}
	return v.atTheCall(byID), nil
}

// takeActionFlow is one run of the action's transaction: what its steps read, and the next ones use.
type takeActionFlow struct {
	s    *Service
	c    *combatTx
	m    authz.Membership
	call takeActionCall
	out  *takeActionOut

	v    combatViewer
	who  playdb.Combatant
	opts *rulesv1.TurnOptions
	// feature says the action is a class or subclass feature's or a race trait's, and action is the option
	// the combatant has for it.
	feature bool
	action  *rulesv1.ActionOption
	// economy is what the action spends; the extra action of Haste pays for it instead.
	economy rulesv1.ActionEconomy
	made    actionEvent
}

func newTakeActionFlow(s *Service, c *combatTx, m authz.Membership, call takeActionCall, out *takeActionOut) *takeActionFlow {
	return &takeActionFlow{s: s, c: c, m: m, call: call, out: out}
}

// run is the transaction: the checks, what the action spends and what it does. It answers the event the
// write stores.
func (f *takeActionFlow) run(ctx context.Context) (any, error) {
	f.out.vitals, f.out.extra = nil, nil
	if err := f.locate(ctx); err != nil {
		return nil, err
	}
	if f.call.actionKey == actionReady { // after locate, whose mount limit refuses every action of a mount but three
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("standard:ready is taken with ReadyService.ReadyAction, which names the trigger"))
	}
	if err := f.choose(); err != nil {
		return nil, err
	}
	if err := f.checkState(); err != nil {
		return nil, err
	}
	if err := f.mayTake(ctx); err != nil {
		return nil, err
	}
	if err := f.c.settleRules(ctx, f.who.ID, f.call.confirmed); err != nil {
		return nil, err
	}
	if err := f.begin(ctx); err != nil {
		return nil, err
	}
	if err := f.spend(ctx); err != nil {
		return nil, err
	}
	if err := f.perform(ctx); err != nil {
		return nil, err
	}
	if err := touch(ctx, f.c); err != nil {
		return nil, err
	}
	f.c.characterID = &f.who.CharacterID
	f.out.made = f.made
	return f.made, nil
}

// begin starts the event, with the state of the turn the undo puts back.
func (f *takeActionFlow) begin(ctx context.Context) error {
	run, err := breakRun(ctx, f.c, f.who)
	if err != nil {
		return err
	}
	who := f.who
	f.made = actionEvent{
		Round: f.c.enc.Round, Secret: who.Hidden, Actor: who.ID, Key: f.call.actionKey, RunBefore: run,
		ActionBefore: who.ActionUsed, BonusBefore: who.BonusActionUsed, ReactionBefore: who.ReactionUsed, DashedBefore: who.Dashed,
		AttacksBefore: who.AttacksMade, DisengagedBefore: who.Disengaged, SurgedBefore: who.ActionSurged,
		AttackKeyBefore: conv.OrZero(who.ActionAttackKey), FlurryBefore: who.BonusAttacksLeft, ExtraUsed: f.call.useExtra,
	}
	return nil
}

// spend writes what the action costs: the extra action or the economy, and Action Surge's gift.
func (f *takeActionFlow) spend(ctx context.Context) error {
	if f.call.useExtra {
		// The extra action pays for it: the action of the turn stays.
		f.economy = rulesv1.ActionEconomy_ACTION_ECONOMY_FREE
		if err := f.c.q.SetCombatantExtraActionUsed(ctx, playdb.SetCombatantExtraActionUsedParams{ID: f.who.ID, ExtraActionUsed: true}); err != nil {
			return fmt.Errorf("spend the extra action: %w", err)
		}
	}
	after := f.afterEconomy()
	if f.call.actionKey == actionSurge {
		after.ActionUsed = false
		if err := f.surge(ctx); err != nil {
			return err
		}
	}
	if err := f.c.q.SetCombatantEconomy(ctx, playdb.SetCombatantEconomyParams{
		ID: f.who.ID, ActionUsed: after.ActionUsed, BonusActionUsed: after.BonusActionUsed, ReactionUsed: after.ReactionUsed, Dashed: after.Dashed,
	}); err != nil {
		return fmt.Errorf("spend the action: %w", err)
	}
	if f.economy == rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION {
		return recordReaction(ctx, f.c, f.who.ID, f.call.actionKey)
	}
	return nil
}

// afterEconomy is the combatant with the economy the action spends marked used.
func (f *takeActionFlow) afterEconomy() playdb.Combatant {
	after := f.who
	switch f.economy {
	case rulesv1.ActionEconomy_ACTION_ECONOMY_BONUS_ACTION:
		after.BonusActionUsed = true
	case rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION:
		after.ReactionUsed = true
	case rulesv1.ActionEconomy_ACTION_ECONOMY_FREE, rulesv1.ActionEconomy_ACTION_ECONOMY_MOVEMENT:
		// costs no economy (Surto de ação)
	default:
		after.ActionUsed = true
	}
	return after
}

// surge is Action Surge: an additional action this turn, with the attacks of the Attack action.
func (f *takeActionFlow) surge(ctx context.Context) error {
	id := f.who.ID
	if err := f.c.q.SetCombatantActionSurged(ctx, playdb.SetCombatantActionSurgedParams{ID: id, ActionSurged: true}); err != nil {
		return fmt.Errorf("mark the action surge: %w", err)
	}
	if err := f.c.q.SetCombatantAttacksMade(ctx, playdb.SetCombatantAttacksMadeParams{ID: id, AttacksMade: 0}); err != nil {
		return fmt.Errorf("give the action back: %w", err)
	}
	// The new Attack action starts from nothing.
	if err := f.c.q.SetCombatantAttackState(ctx, playdb.SetCombatantAttackStateParams{ID: id, BonusAttacksLeft: f.who.BonusAttacksLeft}); err != nil {
		return fmt.Errorf("forget the last attack: %w", err)
	}
	return nil
}
