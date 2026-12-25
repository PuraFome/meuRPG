package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/resourcepool"
	"github.com/PuraFome/meuRPG/backend/internal/play/vitalsdiff"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// layCall is what UseLayOnHands reads from its request before the change.
type layCall struct {
	fr     flowRequest
	hash   *string
	amount int32
	cure   string
}

// layRun is what the change of UseLayOnHands leaves for after the commit.
type layRun struct {
	made actionEvent
	told []*playv1.CharacterVitals
	v    combatViewer
}

// readLayCall reads and checks the request. The refusals come in the order of the checks below.
func (s *Service) readLayCall(ctx context.Context, req *playv1.UseLayOnHandsRequest) (layCall, error) {
	fr, err := s.flowRequest(ctx, req.GetCampaignId(), req.GetEncounterId(), req.GetActorId(), req.GetTargetId(), req.GetIdempotencyKey())
	if err != nil {
		return layCall{}, err
	}
	if fr.targetID == "" {
		return layCall{}, connect.NewError(connect.CodeNotFound, errors.New("combatant not found"))
	}
	amount, cure, err := layOnHandsEffect(req)
	if err != nil {
		return layCall{}, err
	}
	return layCall{fr: fr, hash: idem.Hash(req), amount: amount, cure: cure}, nil
}

// UseLayOnHands implements playv1connect.ResourceServiceHandler.
func (s *Service) UseLayOnHands(
	ctx context.Context,
	req *connect.Request[playv1.UseLayOnHandsRequest],
) (*connect.Response[playv1.UseLayOnHandsResponse], error) {
	call, err := s.readLayCall(ctx, req.Msg)
	if err != nil {
		return nil, err
	}
	m := call.fr.m
	run := layRun{v: viewerOf(m)}
	res, err := s.write(ctx, combatWrite{m: m, key: call.fr.key, hash: call.hash, kind: eventActionTaken, encounterID: call.fr.encID}, func(c *combatTx) (any, error) {
		run.told = nil
		return s.layOnHandsIn(ctx, c, call, &run)
	})
	if err != nil {
		return nil, s.dbError(ctx, "use lay on hands", err)
	}
	ev, err := resultEvent(res, run.made)
	if err != nil {
		return nil, s.dbError(ctx, "read the lay on hands", err)
	}
	if run.v, err = s.viewerAfter(ctx, m, res, run.v); err != nil {
		return nil, s.dbError(ctx, "work out what the player sees", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishEncounterChanged(ctx, m.CampaignID, d.enc)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, !ev.Secret)
		for _, vit := range run.told {
			s.publishVitals(ctx, m.CampaignID, vit)
		}
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(s.layOnHandsAnswer(ctx, m, out, ev, run.v)), nil
}

// layOnHandsAnswer is the answer of a touch as the caller may read it: the healed amount is the
// master's and the target's player's, and the pool is what the character's own vitals say now.
func (s *Service) layOnHandsAnswer(ctx context.Context, m authz.Membership, out *playv1.Encounter, ev actionEvent, v combatViewer) *playv1.UseLayOnHandsResponse {
	resp := &playv1.UseLayOnHandsResponse{Encounter: out}
	if ev.Res != nil {
		resp.Spent, resp.NothingHappened = ev.Res.Spent, ev.Res.Nothing
		if target, ok := resourcepool.FindInEncounter(out, ev.Target); ok && (v.master || target.GetMine()) {
			healed := ev.Res.Healed
			resp.Healed = &healed
		}
	}
	// What is left in the pool, from the character's own vitals now.
	if cur, err := s.vitals.GetVitals(ctx, m.CampaignID, characterOf(out, ev.Actor)); err == nil {
		resp.PoolLeft, _ = vitalsdiff.PoolLeft(cur, rules.LayOnHandsKey)
	}
	return resp
}

// layOnHandsIn is the change of UseLayOnHands: the flow, the target in reach, the points
// taken from the pool, the touch's effect.
func (s *Service) layOnHandsIn(ctx context.Context, c *combatTx, call layCall, run *layRun) (any, error) {
	m := call.fr.m
	f, err := s.startFlow(ctx, c, m, call.fr.actorID, layOnHandsAction)
	if err != nil {
		return nil, err
	}
	run.v = f.v
	target, err := findCombatant(f.cs, call.fr.targetID, f.v)
	if err != nil {
		return nil, err
	}
	if err := touchReach(c, f.v, f.cs, f.who, target, meleeReachFt); err != nil {
		return nil, err
	}
	if call.cure == "" { // a heal: the dead regain nothing, and no point is taken
		if err := s.refuseTheDead(ctx, c, []playdb.Combatant{target}); err != nil {
			return nil, err
		}
	}
	spent, err := s.layOnHandsCost(ctx, c, f.who.CharacterID, call)
	if err != nil {
		return nil, err
	}
	after, err := s.spendResource(ctx, c, f.who.CharacterID, rules.LayOnHandsKey, spent)
	if err != nil {
		return nil, err
	}
	run.told = append(run.told, after)
	made := f.made
	made.Target, made.Secret = target.ID, f.made.Secret || target.Hidden
	res := &resourceEvent{Kind: resLayOnHands, Spent: spent, Cure: call.cure}
	made.Res = res
	run.made = made
	more, err := s.layOnHandsEffect(ctx, c, target, res, call.amount, call.cure)
	if err != nil {
		return nil, err
	}
	run.told = append(run.told, more...)
	run.made.Heal = false
	return s.finishFlow(ctx, c, &resourceFlow{made: run.made})
}

// layOnHandsCost is the points the touch takes from the pool: a cure costs a fixed number,
// a heal what was drawn, which the pool must hold.
func (s *Service) layOnHandsCost(ctx context.Context, c *combatTx, characterID string, call layCall) (int32, error) {
	pool, err := s.vitals.GetVitalsTx(ctx, c.tx, call.fr.m.CampaignID, characterID)
	if err != nil {
		return 0, err
	}
	left, _ := vitalsdiff.PoolLeft(pool, rules.LayOnHandsKey)
	if call.cure == "" {
		if err := rules.LayOnHandsAmount(int(call.amount), int(left)); err != nil {
			return 0, connect.NewError(connect.CodeInvalidArgument, errors.New("amount must be from 1 to what the pool has left"))
		}
		return call.amount, nil
	}
	var spent int32 = rules.LayOnHandsCureCost
	if left < spent {
		return 0, resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NOT_ENOUGH_POINTS, "there are not enough points in the pool",
			func(b *playv1.ResourceBlocked) { b.Needed, b.Available = spent, left })
	}
	return spent, nil
}

// layOnHandsEffect reads what the request asks of the touch: an amount of points to heal, or
// the cure of a disease or a poison (which costs a fixed number of points).
func layOnHandsEffect(req *playv1.UseLayOnHandsRequest) (amount int32, cure string, err error) {
	switch e := req.GetEffect().(type) {
	case *playv1.UseLayOnHandsRequest_Amount:
		return e.Amount, "", nil
	case *playv1.UseLayOnHandsRequest_Cure:
		switch e.Cure {
		case playv1.LayOnHandsCure_LAY_ON_HANDS_CURE_DISEASE:
			return 0, cureDisease, nil
		case playv1.LayOnHandsCure_LAY_ON_HANDS_CURE_POISON:
			return 0, curePoison, nil
		default:
			return 0, "", connect.NewError(connect.CodeInvalidArgument, errors.New("cure must be a disease or a poison"))
		}
	default:
		return 0, "", connect.NewError(connect.CodeInvalidArgument, errors.New("set amount or cure"))
	}
}

// layOnHandsEffect does what the touch does to the target and fills the event; it returns
// the vitals that changed, to tell the stream after the commit.
func (s *Service) layOnHandsEffect(ctx context.Context, c *combatTx, target playdb.Combatant, res *resourceEvent, amount int32, cure string) ([]*playv1.CharacterVitals, error) {
	typ, err := s.creatureTypeOf(ctx, c, target)
	if err != nil {
		return nil, err
	}
	switch {
	case rules.LayOnHandsNoEffect(typ):
		// "This feature has no effect on undead and constructs": the action and the points
		// are spent, and nothing is said of why.
		res.Nothing, res.Why = true, typ
	case cure == curePoison:
		if !slices.Contains(target.Conditions, conditionPoisoned) {
			res.Nothing, res.Why = true, "no_poison"
			break
		}
		res.CondSet, res.CondBefore = true, slices.Clone(target.Conditions)
		if err := c.q.SetCombatantConditions(ctx, playdb.SetCombatantConditionsParams{
			ID: target.ID, Conditions: nonNil(slices.DeleteFunc(slices.Clone(target.Conditions), func(k string) bool { return k == conditionPoisoned })),
		}); err != nil {
			return nil, fmt.Errorf("neutralize the poison: %w", err)
		}
	case cure == cureDisease:
		// The app tracks no disease: the master gives the effect. The line says it.
	default:
		hit, vit, err := s.healCombatant(ctx, c, target, amount)
		if err != nil {
			return nil, err
		}
		res.Healed, res.HPBefore, res.DeathBefore = hit.Amount, hit.Before, hit.DeathBefore
		if hit.Before != nil && !holdsHP(target) {
			res.DeathBefore = deathOf(target)
		}
		if vit != nil {
			return []*playv1.CharacterVitals{vit}, nil
		}
	}
	return nil, nil
}

// touchReach checks that a player's target is within the touch's reach, as a melee
// attack does (RN-21): on a map both stand on a square and the distance is at most 5 ft;
// without a map (the theatre of the mind) the master judges, and the master is held to
// nothing.
func touchReach(c *combatTx, v combatViewer, cs []playdb.Combatant, who, target playdb.Combatant, reachFt int32) error {
	if v.master || isTheatre(c.enc) {
		return nil
	}
	if !placed(who) || !placed(target) {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_PLACED, "the combatant and the target must be on the map")
	}
	if dist, _ := distanceFt(coverPool(cs, v), who, target); dist > reachFt {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH, "the target is beyond the reach",
			func(b *playv1.EncounterBlocked) { b.MissingFt = dist - reachFt })
	}
	return nil
}

// creatureTypeOf is the SRD type ("undead") of a monster combatant, "" for anyone else.
func (s *Service) creatureTypeOf(ctx context.Context, c *combatTx, target playdb.Combatant) (string, error) {
	key := conv.OrZero(target.MonsterKey)
	if key == "" && target.Kind == kindNPC {
		// A monster the master added is an NPC made from a creature: its sheet knows which.
		chars, err := s.roster.CombatCharacters(ctx, c.tx, c.session.CampaignID, []string{target.CharacterID})
		if err != nil {
			return "", err
		}
		if len(chars) > 0 {
			key = chars[0].MonsterKey
		}
	}
	if key == "" {
		return "", nil
	}
	content, err := s.roster.RulesContent(ctx, c.tx, c.session.CampaignID)
	if err != nil {
		return "", err
	}
	creature, ok := content.CreatureByKey(key)
	if !ok {
		return "", nil
	}
	return creature.Type, nil
}

// The cures of Lay on Hands, as an event keeps them, and the condition a poison is.
const (
	cureDisease       = "disease"
	curePoison        = "poison"
	conditionPoisoned = "condition:poisoned"
)

// layOnHandsBack gives back the points of Lay on Hands, the hit points and the
// conditions it changed on the target.
func (u *undoer) layOnHandsBack(ctx context.Context, ev actionEvent, who playdb.Combatant) error {
	res := ev.Res
	v, err := u.s.spendResource(ctx, u.c, who.CharacterID, rules.LayOnHandsKey, -res.Spent)
	if err != nil {
		return err
	}
	u.keep(v)
	target, ok := u.find(ev.Target)
	if !ok {
		return nil
	}
	if res.HPBefore != nil {
		if err := u.putCreatureOrVitals(ctx, target, *res.HPBefore, res.DeathBefore); err != nil {
			return err
		}
	}
	if res.CondSet {
		return u.setConditionsBack(ctx, target.ID, res.CondBefore)
	}
	return nil
}

// layOnHandsLogView fills the Lay on Hands part of a resource line for the viewer.
func layOnHandsLogView(out *playv1.CombatLogResource, r *resourceEvent, v combatViewer, target playdb.Combatant) {
	out.Key = layOnHandsAction
	switch r.Cure {
	case cureDisease:
		out.Cure = playv1.LayOnHandsCureKind_LAY_ON_HANDS_CURE_KIND_DISEASE
	case curePoison:
		out.Cure = playv1.LayOnHandsCureKind_LAY_ON_HANDS_CURE_KIND_POISON
	}
	if r.Cure == "" && (v.master || v.owns(target)) {
		healed := r.Healed
		out.Healed = &healed
	}
	if v.master && r.Nothing {
		why := r.Why
		out.NothingReason = &why
	}
}

// layOnHandsTargets lists who the paladin can touch: itself and what its reach holds.
func layOnHandsTargets(terrain grid.Terrain, cs []playdb.Combatant, who playdb.Combatant, v combatViewer, theatre bool) *playv1.ResourceTargets {
	touch := resourcepool.ResourceList(layOnHandsAction)
	self := int32(0) // the paladin's distance to itself
	touch.Targets = append(touch.Targets, &playv1.ResourceTarget{Target: &playv1.TargetInReach{CombatantId: who.ID, Label: who.Label, State: stateOf(who), DistanceFt: &self}})
	for _, t := range targetsFor(terrain, cs, who, v, meleeReachFt, targetScope{theatre: theatre}) {
		touch.Targets = append(touch.Targets, &playv1.ResourceTarget{Target: t})
	}
	return touch
}
