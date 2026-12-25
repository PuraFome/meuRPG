package play

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// perform does what the action does to the turn: a standard action's own, or the one a feature performs
// (Cunning Action's Dash, Step of the Wind's Disengage), and what the feature itself does.
func (f *takeActionFlow) perform(ctx context.Context) error {
	standard := f.call.actionKey
	if f.feature {
		var err error
		if standard, err = f.performFeature(ctx); err != nil {
			return err
		}
	}
	if err := f.performStandard(ctx, standard); err != nil {
		return err
	}
	// Step of the Wind (SRD 5.1, Monk): its Disengage or Dash also doubles the
	// jump distance for the rest of the turn.
	if f.feature && strings.HasPrefix(f.call.actionKey, combat.StepOfTheWindFeature+":") {
		return f.doubleJump(ctx)
	}
	return nil
}

// performStandard is the dispatch of the standard actions that change the turn: Dodge, Dash and
// Disengage. The others (Search, Ready, Use an Object) only spend the economy.
func (f *takeActionFlow) performStandard(ctx context.Context, standard string) error {
	switch standard {
	case actionDodge:
		return f.dodge(ctx)
	case actionDash:
		return markDashed(ctx, f.c.q, f.who.ID)
	case actionDisengage:
		return f.disengage(ctx)
	}
	return nil
}

// dodge is the Dodge action (or Patient Defense, which takes it): it lasts until the start of the
// dodger's next turn.
func (f *takeActionFlow) dodge(ctx context.Context) error {
	phase := "start_of_turn"
	st, err := f.s.addState(ctx, f.c, f.who, stateDodging, nil, &f.who.ID, &phase, nil, 0)
	if err != nil {
		return err
	}
	f.made.StateID = st.ID
	return nil
}

// disengage is the Disengage action: no opportunity attacks for the rest of the turn
// (the opportunity attack reads the flag).
func (f *takeActionFlow) disengage(ctx context.Context) error {
	if err := f.c.q.SetCombatantDisengaged(ctx, playdb.SetCombatantDisengagedParams{ID: f.who.ID, Disengaged: true}); err != nil {
		return fmt.Errorf("mark the disengage: %w", err)
	}
	return nil
}

// doubleJump doubles the jump distance for the rest of the turn.
func (f *takeActionFlow) doubleJump(ctx context.Context) error {
	if err := f.c.q.SetCombatantJumpDoubled(ctx, playdb.SetCombatantJumpDoubledParams{ID: f.who.ID, JumpDoubled: true}); err != nil {
		return fmt.Errorf("double the jump distance: %w", err)
	}
	f.made.JumpDoubled, f.made.JumpDoubledBefore = true, f.who.JumpDoubled
	return nil
}

// performFeature does what a feature action does by itself and answers the standard action it performs,
// when it is one.
func (f *takeActionFlow) performFeature(ctx context.Context) (string, error) {
	sheet, err := f.s.sheetOf(ctx, f.c.tx, f.m.CampaignID, f.who)
	if err != nil {
		return "", err
	}
	key := f.call.actionKey
	fi := slices.IndexFunc(sheet.FeatureActions, func(a link.FeatureAction) bool { return a.Key == key })
	if fi < 0 {
		return "", connect.NewError(connect.CodeInvalidArgument, errors.New("action_key is not one of the character's feature actions"))
	}
	fa := sheet.FeatureActions[fi]
	standard := key
	if fa.Standard != "" {
		standard = fa.Standard
	}
	if standard == contestrule.ActionHide || standard == contestrule.ActionHelp {
		return "", errHideOrHelp()
	}
	spent, err := f.spendFeatureUse(ctx, fa)
	if err != nil {
		return "", err
	}
	if fa.State != "" { // the card of a table's state starts or ends it, and does nothing else
		return standard, f.toggleState(ctx, fa)
	}
	if err := f.performKind(ctx, sheet, fa, spent); err != nil {
		return "", err
	}
	return standard, f.s.beginFeatureState(ctx, f.c, f.v, f.who, key, sheet, f.call.frenzy, &f.made)
}

// spendFeatureUse spends the uses of the feature's resource (one, or what the table's content sets: its cost, or the
// number the player picked from the range), read in this transaction: only a player's character counts them, and a pool
// of points (Cura pelas mãos) is the master's. It returns how many it spent.
func (f *takeActionFlow) spendFeatureUse(ctx context.Context, fa link.FeatureAction) (int, error) {
	if fa.SpendsSlot {
		if f.who.Kind != kindPlayer { // a feature never spends an NPC's slot: the master heals it by hand
			return 0, connect.NewError(connect.CodeInvalidArgument, errors.New("this is for a player's character; the master adjusts an NPC by hand"))
		}
		return f.spendSlot(ctx)
	}
	if fa.Resource == "" || fa.Pool || f.who.Kind != kindPlayer {
		return 0, nil
	}
	n, err := f.pickSpend(ctx, fa)
	if err != nil {
		return 0, err
	}
	vitals, err := f.s.spendResource(ctx, f.c, f.who.CharacterID, fa.Resource, clamp32(n, 0, math.MaxInt32))
	if err != nil {
		return 0, err
	}
	f.out.vitals = vitals
	f.made.Resource = fa.Resource
	if fa.Cost > 0 || fa.CostMax > 0 { // the table's content sets the cost: the answer says what was spent
		f.made.PointsSpent = clamp32(n, 0, math.MaxInt32)
	}
	if fa.GivesSlot > 0 {
		return n, f.giveSlot(ctx, fa.GivesSlot, n)
	}
	return n, nil
}

// performKind is the dispatch of the feature actions with an effect of their own on the numbers; the
// others only spend the economy and a use.
func (f *takeActionFlow) performKind(ctx context.Context, sheet link.Sheet, fa link.FeatureAction, spent int) error {
	switch f.call.actionKey {
	case slowFallAction:
		return f.cutFall(ctx, sheet)
	case flurryOfBlows:
		return f.flurry(ctx, sheet)
	case secondWind:
		return f.healFighter(ctx, sheet)
	case wholenessOfBody:
		return f.healMonk(ctx, sheet)
	case preserveLifeAction:
		return f.preserveLife(ctx, sheet)
	case turnUndeadAction:
		return f.turnUndead(ctx, sheet)
	}
	if givesResult(fa) {
		return f.grantResult(ctx, fa, spent)
	}
	return nil
}

// cutFall is the monk's Slow Fall: it cuts the damage of the last fall.
func (f *takeActionFlow) cutFall(ctx context.Context, sheet link.Sheet) error {
	cuts, taken, err := f.s.slowFall(ctx, f.c, f.who, sheet.MonkLevel)
	if err != nil {
		return err
	}
	f.made.FallCuts, f.made.Amount = cuts, taken
	// The monk's own questions about the fall (Slow Fall, and a Feather Fall it can cast too) close with the
	// reaction it spent: an undo opens them again.
	open, err := openWindowsOf(ctx, f.c)
	if err != nil {
		return err
	}
	for _, w := range open {
		if k := reaction.Kind(w.Kind); (k == reaction.SlowFall || k == reaction.FeatherFall) && conv.OrZero(w.ReactorID) == f.who.ID {
			f.made.ClosedWindows = append(f.made.ClosedWindows, w.ID)
		}
	}
	return nil
}

// flurry is Flurry of Blows: it comes right after the Attack action; its two unarmed strikes are rolled
// as attacks (the master has the last word).
func (f *takeActionFlow) flurry(ctx context.Context, sheet link.Sheet) error {
	who := f.who
	last, hasLast := lastAttack(sheet, who)
	if !f.v.master && (!who.ActionUsed || who.AttacksMade == 0 || !hasLast || last.WholeAction()) {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ATTACK_ACTION_FIRST, "Flurry of Blows comes after the Attack action")
	}
	if err := f.c.q.SetCombatantAttackState(ctx, playdb.SetCombatantAttackStateParams{ID: who.ID, ActionAttackKey: who.ActionAttackKey, BonusAttacksLeft: flurryStrikes}); err != nil {
		return fmt.Errorf("give the flurry strikes: %w", err)
	}
	return nil
}

// healFighter is Retomar o fôlego: it heals the fighter and keeps the vitals for the answer.
func (f *takeActionFlow) healFighter(ctx context.Context, sheet link.Sheet) error {
	vit, err := f.s.secondWind(ctx, f.c, f.m, f.v, f.who, sheet.FighterLevel, f.call.in, f.call.rolled, &f.made)
	if err != nil {
		return err
	}
	if vit != nil {
		f.out.vitals = vit
	}
	return nil
}

// healMonk is Integridade Corporal: it heals the monk three times its monk level and keeps the vitals for the answer.
func (f *takeActionFlow) healMonk(ctx context.Context, sheet link.Sheet) error {
	vit, err := f.s.wholenessOfBodyHeal(ctx, f.c, f.who, sheet.MonkLevel, &f.made)
	if err != nil {
		return err
	}
	if vit != nil {
		f.out.vitals = vit
	}
	return nil
}

// The feature actions with their own effect on the numbers (the others only
// spend the economy and a use and go to the log). The keys are the SRD feature
// keys ("feature:second-wind").
const (
	secondWind      = "feature:second-wind"
	actionSurge     = "feature:action-surge-1-use"
	wholenessOfBody = "feature:wholeness-of-body"
)

// secondWindDieSides is the die Second Wind rolls: a d10.
const secondWindDieSides = 10

// secondWind is Retomar o fôlego: 1d10 plus the fighter's level of hit points,
// rolled like a damage (RN-18) and healed through the vitals (or the NPC's hit
// points). It fills the event with the roll and what changed, and returns the
// vitals of a player's character.
func (s *Service) secondWind(ctx context.Context, c *combatTx, m authz.Membership, v combatViewer, who playdb.Combatant, fighterLevel int, in rollInput, rolled bool, ev *actionEvent) (*playv1.CharacterVitals, error) {
	if !rolled {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("set roll_in_app or typed_sum for Retomar o fôlego"))
	}
	if !v.master {
		if err := s.mustRollThisWay(ctx, c.tx, m, in); err != nil {
			return nil, err
		}
	}
	expr := dice.Expr{Count: 1, Sides: secondWindDieSides, Modifier: fighterLevel}
	var roll dice.Result
	var err error
	if in.inApp {
		if roll, err = dice.Roll(s.roller, expr); err != nil {
			return nil, fmt.Errorf("roll the d10: %w", err)
		}
	} else if roll, err = dice.Physical(expr, in.typed); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("typed_sum must be 1 to 10"))
	}
	hit, vit, err := s.healCombatant(ctx, c, who, clamp32(max(roll.Total, 0), 0, math.MaxInt32))
	if err != nil {
		return nil, err
	}
	ev.Heal, ev.DiceCount, ev.DiceSides, ev.Faces = true, 1, 10, faces32(roll.Faces)
	ev.Modifier, ev.Total, ev.Physical = clamp32(fighterLevel, 0, 100), clamp32(roll.Total, 0, math.MaxInt32), roll.Physical
	ev.Amount, ev.Before, ev.After, ev.DeathBefore = hit.Amount, hit.Before, hit.After, hit.DeathBefore
	return vit, nil
}

// wholenessOfBodyHealPerLevel is the hit points Wholeness of Body gives for each monk level.
const wholenessOfBodyHealPerLevel = 3

// wholenessOfBodyHeal is Integridade Corporal: three times the monk level of hit points, with no roll, healed through
// the vitals like Second Wind. It fills the event with what changed and returns the character's vitals.
func (s *Service) wholenessOfBodyHeal(ctx context.Context, c *combatTx, who playdb.Combatant, monkLevel int, ev *actionEvent) (*playv1.CharacterVitals, error) {
	amount := clamp32(max(monkLevel, 0)*wholenessOfBodyHealPerLevel, 0, math.MaxInt32)
	hit, vit, err := s.healCombatant(ctx, c, who, amount)
	if err != nil {
		return nil, err
	}
	ev.Heal = true
	ev.Amount, ev.Before, ev.After, ev.DeathBefore = hit.Amount, hit.Before, hit.After, hit.DeathBefore
	return vit, nil
}

// breakRun ends the running start of a combatant that acts (an action, an attack,
// a spell): the moves on foot add up only when nothing comes between them. It
// returns the run it broke, for the event's undo.
func breakRun(ctx context.Context, c *combatTx, who playdb.Combatant) (int32, error) {
	if who.LastMoveDft == 0 {
		return 0, nil
	}
	if err := c.q.SetCombatantRun(ctx, playdb.SetCombatantRunParams{ID: who.ID, LastMoveDft: 0}); err != nil {
		return 0, fmt.Errorf("break the running start: %w", err)
	}
	return who.LastMoveDft, nil
}
