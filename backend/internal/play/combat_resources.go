package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/featureuse"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/resourcepool"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The four class resource flows that move more than a use: Lay on Hands, Flexible
// Casting (creating a slot, converting one) and Bardic Inspiration (SRD 5.1,
// Paladin 1, Sorcerer 2, Bard 1). Each is an action of the turn, so it goes through
// the combat's write (one transaction, the idempotency key, the event, the fog), writes
// an `action_taken` event with a resourceEvent in it, and the undo takes it back.

// The feature actions the flows are taken as: the options list them, and TakeAction
// refuses them, because they need more than a use (a target, a number of points).
const (
	layOnHandsAction    = "feature:lay-on-hands"
	flexibleCreate      = "feature:flexible-casting-creating-spell-slots"
	flexibleConvert     = "feature:flexible-casting-converting-spell-slot"
	bardicInspirationFt = "feature:bardic-inspiration-d6"
)

// resourceFlowActions are the feature actions that have a flow of their own.
var resourceFlowActions = []string{layOnHandsAction, flexibleCreate, flexibleConvert, bardicInspirationFt}

// What a resource event did (resourceEvent.Kind).
const (
	resLayOnHands = "lay_on_hands"
	resCreateSlot = "create_slot"
	resConvert    = "convert_slot"
	resBardicGive = "bardic_give"
	resBardicUse  = "bardic_use"
)

// resourceEvent is what a class resource flow did, as an action_taken event keeps it:
// numbers and keys only. The `Before` fields are what the undo puts back.
type resourceEvent struct {
	Kind string `json:"kind"`
	// Spent is the points (or uses) taken from the resource, Healed the hit points the
	// target regained (Lay on Hands), Cure the cure ("disease", "poison"), SlotLevel the
	// slot created or converted, Gained the sorcery points a conversion gave.
	Spent     int32  `json:"spent,omitempty"`
	Healed    int32  `json:"healed,omitempty"`
	Cure      string `json:"cure,omitempty"`
	SlotLevel int32  `json:"slot_level,omitempty"`
	Gained    int32  `json:"gained,omitempty"`
	// Nothing says the touch did nothing, and Why is the master's alone: "undead",
	// "construct" or "no_poison".
	Nothing bool   `json:"nothing,omitempty"`
	Why     string `json:"why,omitempty"`
	// What the target had before, for the undo: hit points, death saves, conditions.
	HPBefore    *hpState    `json:"hp_before,omitempty"`
	DeathBefore *deathState `json:"death_before,omitempty"`
	CondSet     bool        `json:"cond_set,omitempty"`
	CondBefore  []string    `json:"cond_before,omitempty"`
	// Bardic Inspiration: the die given and the round it runs out in.
	Sides        int32 `json:"sides,omitempty"`
	ExpiresRound int32 `json:"expires_round,omitempty"`
	// Keys are the Metamagic options a casting used (resMetamagic).
	Keys []string `json:"keys,omitempty"`
	// Face is the face of the Bardic Inspiration die added to an attack roll (resBardicUse),
	// with Sides, the bard that gave it (FromID) and the round it would have run out in.
	Face   int32  `json:"face,omitempty"`
	FromID string `json:"from_id,omitempty"`
}

// resourceFlow is what the closure of a flow works with after the action is spent.
type resourceFlow struct {
	m    authz.Membership
	v    combatViewer
	cs   []playdb.Combatant
	who  playdb.Combatant
	made actionEvent
}

// flowActionOf is the feature action of the character the flow takes: one it has, and not one taken with UseFeature.
func (s *Service) flowActionOf(ctx context.Context, c *combatTx, m authz.Membership, who playdb.Combatant, actionKey string) (*rulesv1.ActionOption, error) {
	opts, err := s.optionsOf(ctx, c.tx, m.CampaignID, who)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(opts.GetFeatureActions(), func(a *rulesv1.ActionOption) bool { return a.GetAction().GetKey() == actionKey })
	if i < 0 {
		return nil, resourceBlocked(playv1.ResourceBlockedReason_RESOURCE_BLOCKED_REASON_NOT_AVAILABLE, "the character does not have this feature")
	}
	action := opts.GetFeatureActions()[i]
	if action.GetViaUseFeature() {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("use UseFeature"))
	}
	return action, nil
}

// startRefusal is the refusal of an action the options show disabled, which a spent economy is not for the master.
func startRefusal(v combatViewer, action *rulesv1.ActionOption) error {
	if action.GetEnabled() || (v.mayGoPast() && featureuse.MasterMayOverride(action.GetReason().GetCode())) {
		return nil
	}
	return featureError(action.GetReason(), v.master)
}

// startFlow does what every flow begins with inside the change: the combatant is the
// caller's, it is its turn, the feature action is one it has and may take (the master
// is held to nothing of the economy: these requests confirm no rule), and the action
// is spent. It returns the event to fill in.
func (s *Service) startFlow(ctx context.Context, c *combatTx, m authz.Membership, actorID, actionKey string) (*resourceFlow, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	v := c.viewer(m, cs) // the fog: an NPC the player does not see is not found
	who, err := findCombatant(cs, actorID, v)
	if err != nil {
		return nil, err
	}
	if err := v.mayAct(who); err != nil {
		return nil, err
	}
	if who.Kind != kindPlayer {
		// These flows are a player's (they write its vitals); the master adjusts an NPC by hand.
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("this is for a player's character; the master adjusts an NPC by hand"))
	}
	action, err := s.flowActionOf(ctx, c, m, who, actionKey)
	if err != nil {
		return nil, err
	}
	if err := s.mustActNow(ctx, c, who); err != nil {
		return nil, err
	}
	if err := startRefusal(v, action); err != nil {
		return nil, err
	}
	run, err := breakRun(ctx, c, who)
	if err != nil {
		return nil, err
	}
	made := actionEvent{
		Round: c.enc.Round, Secret: who.Hidden, Actor: who.ID, Key: actionKey, RunBefore: run,
		ActionBefore: who.ActionUsed, BonusBefore: who.BonusActionUsed, ReactionBefore: who.ReactionUsed, DashedBefore: who.Dashed,
		AttacksBefore: who.AttacksMade, DisengagedBefore: who.Disengaged, SurgedBefore: who.ActionSurged,
		AttackKeyBefore: conv.OrZero(who.ActionAttackKey), FlurryBefore: who.BonusAttacksLeft,
	}
	after := who
	switch action.GetAction().GetEconomy() {
	case rulesv1.ActionEconomy_ACTION_ECONOMY_BONUS_ACTION:
		after.BonusActionUsed = true
	case rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION:
		after.ReactionUsed = true
	case rulesv1.ActionEconomy_ACTION_ECONOMY_FREE, rulesv1.ActionEconomy_ACTION_ECONOMY_MOVEMENT:
		// costs no economy
	default:
		after.ActionUsed = true
	}
	if err := spendFeatureEconomy(ctx, c, after, actionKey, action.GetAction().GetEconomy()); err != nil {
		return nil, err
	}
	c.characterID = &who.CharacterID
	return &resourceFlow{m: m, v: v, cs: cs, who: who, made: made}, nil
}

// spendFeatureEconomy writes the economy a feature's action spent and, when it is a reaction,
// records the feature's key as the kind of the reaction.
func spendFeatureEconomy(ctx context.Context, c *combatTx, after playdb.Combatant, actionKey string, economy rulesv1.ActionEconomy) error {
	if err := c.q.SetCombatantEconomy(ctx, playdb.SetCombatantEconomyParams{
		ID: after.ID, ActionUsed: after.ActionUsed, BonusActionUsed: after.BonusActionUsed, ReactionUsed: after.ReactionUsed, Dashed: after.Dashed,
	}); err != nil {
		return fmt.Errorf("spend the action: %w", err)
	}
	if economy != rulesv1.ActionEconomy_ACTION_ECONOMY_REACTION {
		return nil
	}
	return recordReaction(ctx, c, after.ID, actionKey)
}

// finishFlow touches the combat's revision, which every change does.
func (s *Service) finishFlow(ctx context.Context, c *combatTx, f *resourceFlow) (actionEvent, error) {
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	return f.made, nil
}

// flowRequest is what every flow reads from its request.
type flowRequest struct {
	m                        authz.Membership
	key                      string
	encID, actorID, targetID string
}

func (s *Service) flowRequest(ctx context.Context, campaignID, encounterID, actorID, targetID, rawKey string) (flowRequest, error) {
	m, err := authz.RequireCampaignMember(ctx, campaignID)
	if err != nil {
		return flowRequest{}, err
	}
	key, err := parseKey(rawKey)
	if err != nil {
		return flowRequest{}, err
	}
	encID, err := parseCombatID(encounterID, "encounter")
	if err != nil {
		return flowRequest{}, err
	}
	actor, err := parseCombatID(actorID, "combatant")
	if err != nil {
		return flowRequest{}, err
	}
	out := flowRequest{m: m, key: key, encID: encID, actorID: actor}
	if targetID != "" {
		if out.targetID, err = parseCombatID(targetID, "combatant"); err != nil {
			return flowRequest{}, err
		}
	}
	return out, nil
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

// characterOf is the character a combatant of the combat stands for, "" when the caller
// does not see it (a player gets the character of a player's own combatants and the
// party's).
func characterOf(e *playv1.Encounter, combatantID string) string {
	if c, ok := resourcepool.FindInEncounter(e, combatantID); ok {
		return c.GetCharacterId()
	}
	return ""
}

// takeBackResource puts back what a class resource flow did, for the master's undo
// (the economy comes back with the rest of the action): the points or the use it spent,
// the hit points and conditions of the target, the slot Flexible Casting made or used,
// the die the bard gave.
func (u *undoer) takeBackResource(ctx context.Context, ev actionEvent, who playdb.Combatant) error {
	campaign := u.c.session.CampaignID
	res := ev.Res
	switch res.Kind {
	case resLayOnHands:
		return u.layOnHandsBack(ctx, ev, who)
	case resCreateSlot:
		v, err := u.s.vitals.UndoCreateSpellSlot(ctx, u.c.tx, campaign, who.CharacterID, int(res.SlotLevel), int(res.Spent))
		if err != nil {
			return err
		}
		u.keep(v)
	case resConvert:
		v, err := u.s.vitals.UndoConvertSpellSlot(ctx, u.c.tx, campaign, who.CharacterID, int(res.SlotLevel), int(res.Gained))
		if err != nil {
			return err
		}
		u.keep(v)
	case resBardicGive:
		return u.bardicGiveBack(ctx, ev, who)
	case resSlotGive, resSlotSpend:
		return u.slotBack(ctx, res, who.CharacterID)
	}
	return nil
}

// resourceLogView is a class resource line of the combat log as the viewer reads it:
// what was spent is the table's to see (a bard spending a use, a paladin's pool going
// down); the hit points a touch gave back are the master's and the target's player's
// (on an NPC the number would say how many were missing); why a touch did nothing is the
// master's alone (it would name a creature's type); the die the bard gave, and when it
// runs out, are the bard's, the holder's and the master's (RN-10, RN-20).
func resourceLogView(ev actionEvent, v combatViewer, actor, target playdb.Combatant) *playv1.CombatLogResource {
	r := ev.Res
	if r == nil {
		return nil
	}
	out := &playv1.CombatLogResource{Spent: r.Spent, SlotLevel: r.SlotLevel, Gained: r.Gained, NothingHappened: r.Nothing}
	switch r.Kind {
	case resLayOnHands:
		layOnHandsLogView(out, r, v, target)
	case resCreateSlot:
		out.Key = flexibleCreate
	case resConvert:
		out.Key = flexibleConvert
	case resSlotGive:
		out.Key = ev.Key
	case resSlotSpend:
		out.Key = ev.Key
		if ev.Heal && (v.master || v.owns(actor) || v.owns(target)) { // the hit points are the master's and the players' own
			healed := ev.Amount
			out.Healed = &healed
		}
	case resBardicGive:
		out.Key = bardicInspirationFt
		if v.master || v.owns(actor) || v.owns(target) {
			out.DieSides, out.ExpiresAtRound = r.Sides, r.ExpiresRound
		}
	}
	return out
}

// resourceTargetsFor lists, for the feature actions that pick a creature (Cura pelas
// Mãos, Inspiração de Bardo), who the combatant can pick, as the viewer sees them: the
// combatants it sees, with the distance and whether the action cannot reach them. Lay on
// Hands reaches 5 ft and may touch the paladin itself; Bardic Inspiration reaches 60 ft
// and never the bard, and a creature that cannot get a die says why, in words that name
// no creature's type (RN-10).
func resourceTargetsFor(terrain grid.Terrain, cs []playdb.Combatant, who playdb.Combatant, v combatViewer, opts *rulesv1.TurnOptions, enc playdb.Encounter) []*playv1.ResourceTargets {
	if who.Kind != kindPlayer {
		return nil
	}
	has := func(key string) bool {
		return slices.ContainsFunc(opts.GetFeatureActions(), func(a *rulesv1.ActionOption) bool { return a.GetAction().GetKey() == key })
	}
	theatre := isTheatre(enc)
	var out []*playv1.ResourceTargets
	if has(layOnHandsAction) {
		out = append(out, layOnHandsTargets(terrain, cs, who, v, theatre))
	}
	if has(bardicInspirationFt) {
		out = append(out, bardicInspirationTargets(terrain, cs, who, v, enc))
	}
	return out
}
