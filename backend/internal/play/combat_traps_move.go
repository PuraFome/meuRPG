package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/moving"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// ---- the hook MoveCombatant calls ----

// trapHook is a move's side of the traps: it makes the move stop at the area of an
// armed "Ao entrar na área" trap, and, once the move is made, fires what it
// entered. MoveCombatant creates one with newTrapHook, passes stops() to
// Terrain.MoveUntil, tells it where the mover landed and calls finish where it used
// to return the move's event. The hook also carries the webs a walk ends on.
type trapHook struct {
	s      *Service
	mapID  string
	mover  playdb.Combatant
	origin grid.Square
	// space is what the mover takes where it comes down (landed).
	space grid.Space
	// traps are the armed "Ao entrar na área" traps the mover is not standing in.
	traps []maplink.Trap
	webs  grid.Squares // of the areas that end this walk on their first square (stopAtWebs)
	// ground is what the squares held at each step are read from (grid.Terrain.Held); zero for one square.
	ground grid.Terrain
	// entered are the traps the move entered, at the first step that entered one (moving.TrapsEntered).
	entered []maplink.Trap
	// fired is what the move fired; set by fireAll, read after the commit.
	fired []*trapFireEvent
}

// newTrapHook reads the armed traps of the combat's map that this mover may fire:
// a player's character or a creature of one, in a combat that is running. An NPC,
// a combat that has not begun and a map with no traps give a hook with no
// traps. A failure to read them is the move's failure: the read runs in the
// move's transaction, where a failed statement aborts it, so swallowing the error
// would turn a retryable conflict (40001) into a 25P02.
func (s *Service) newTrapHook(ctx context.Context, tx pgx.Tx, campaignID string, enc playdb.Encounter, cs []playdb.Combatant, mover playdb.Combatant) (*trapHook, error) {
	th := &trapHook{s: s, mover: mover}
	if s.traps == nil || enc.MapID == nil || enc.Status != statusActive || mover.Kind == kindNPC || !placed(mover) {
		return th, nil
	}
	th.mapID, th.origin = *enc.MapID, squareOfCombatant(mover)
	th.space = grid.SpaceOf(th.origin, sizeToGrid[sizeKey(mover.Size)])
	traps, err := s.traps.Traps(ctx, tx, campaignID, th.mapID) // inside the move's transaction: a trap disarmed or deleted meanwhile makes it retry, and is simply not there
	if err != nil {
		return nil, fmt.Errorf("read the map's traps: %w", err)
	}
	for _, t := range traps {
		if t.Armed() && t.OnEnter && len(t.Squares) > 0 && !spaceOf(cs, mover).Any(t.Covers) { // a rider getting off stood in its mount's
			th.traps = append(th.traps, t)
		}
	}
	if len(th.traps) > 0 && th.space.Side > 1 { // a squeezed step enters only the squares it holds
		if th.ground, err = s.terrainOf(ctx, tx, campaignID, enc); err != nil {
			return nil, err
		}
	}
	return th, nil
}

// stops is the set of squares the move must stop at: the areas of the armed traps and of the webs.
// nil when there are none (MoveUntil then ignores it).
func (th *trapHook) stops() grid.Set {
	if th == nil || len(th.traps)+len(th.webs) == 0 {
		return nil
	}
	all := slices.Clone(th.webs)
	for _, t := range th.traps {
		all = append(all, t.Squares...)
	}
	return all
}

// marked records that the walk to to entered a stop square (Stopped.Marked): the step that did takes the whole space.
func (th *trapHook) marked(st grid.Stopped, to grid.Square) {
	if th != nil && st.Marked {
		th.enter(moving.StepSpace(th.ground, th.space.MoveTo(th.origin), to, st.MarkedAt))
	}
}

// landed records where the mover ended (a jump, the master's move), with its whole space.
func (th *trapHook) landed(at grid.Square) {
	if th != nil {
		th.enter(th.ground.Held(th.space.MoveTo(at)))
	}
}

// enter keeps the traps on s, where the mover came; an earlier entry stays.
func (th *trapHook) enter(s grid.Space) {
	if len(th.entered) == 0 {
		th.entered = moving.TrapsEntered(th.traps, s)
	}
}

// finish is fireAll over the move's event: cs are the combatants before the move, moved the mover after it.
func (th *trapHook) finish(ctx context.Context, c *combatTx, made actionEvent, cs []playdb.Combatant, moved playdb.Combatant) (any, error) {
	return th.fireAll(ctx, c, eventCombatantMoved, c.withSpentMarks(made), cs, moved)
}

// fireAll fires the traps entered, one by one, and returns the change's own event: made when none fired, else the last
// firing. Before each firing lands, the event so far is written (closeBefore), so that it keeps what it did and the firing
// comes after it in the history.
func (th *trapHook) fireAll(ctx context.Context, c *combatTx, kind string, made actionEvent, cs []playdb.Combatant, moved playdb.Combatant) (actionEvent, error) {
	own := made
	if th == nil {
		return own, nil
	}
	for _, trap := range th.entered {
		ev := &trapFireEvent{PointID: trap.PointID, MapID: trap.MapID}
		prev, err := th.s.triggerInCombat(ctx, c, trap, ev)
		if errors.Is(err, maplink.ErrTrapNotArmed) {
			continue // fired or disarmed meanwhile: the mover's change stands
		}
		if err != nil {
			return own, err
		}
		if err := th.s.closeBefore(ctx, c, kind, own); err != nil {
			return own, err
		}
		kind, c.kind = eventTrapTriggered, eventTrapTriggered
		if err := th.fire(ctx, c, trap, prev, ev, cs, moved); err != nil {
			return own, err
		}
		th.fired = append(th.fired, ev)
		own = actionEvent{Round: c.enc.Round, Actor: moved.ID, Trap: ev, StoppedEarly: made.StoppedEarly, OnTurn: made.OnTurn, MoveID: made.MoveID}
	}
	return own, nil
}

// closeBefore writes the event of what came before a firing, with all it ended and its areas' lines.
func (s *Service) closeBefore(ctx context.Context, c *combatTx, kind string, own actionEvent) error {
	if err := s.settleSpaces(ctx, c); err != nil {
		return err
	}
	if err := s.pruneHolds(ctx, c, ""); err != nil {
		return err
	}
	if err := s.releaseLeavers(ctx, c); err != nil {
		return err
	}
	own.conditionsBefore, c.conditionsBefore = c.conditionsBefore, conditionsBefore{}
	kept, err := keepCaught(ctx, c, c.takeEnded(c.from, own))
	if err != nil {
		return err
	}
	if err := insertEvent(ctx, c, kind, &c.actorUserID, nil, kept); err != nil {
		return err
	}
	c.caught = nil
	return flushZoneLines(ctx, c)
}

// fire rolls a firing that has started on everyone it catches.
func (th *trapHook) fire(ctx context.Context, c *combatTx, trap, prev maplink.Trap, ev *trapFireEvent, cs []playdb.Combatant, moved playdb.Combatant) error {
	if len(th.fired) > 0 { // the firing before may have hurt the mover
		var err error
		if cs, err = listCombatants(ctx, c); err != nil {
			return err
		}
		if now, ok := combatantByID(cs, moved.ID); ok {
			moved = now
		}
	}
	// Who is caught: the mover, and, when the trap hits the area, everyone in it.
	after := slices.Clone(cs)
	if i := slices.IndexFunc(after, func(o playdb.Combatant) bool { return o.ID == moved.ID }); i >= 0 {
		after[i] = moved
	}
	if rider := riderOf(after, moved.ID); rider != nil { // the rider went along on the mount's square
		rider.GridCol, rider.GridRow = moved.GridCol, moved.GridRow
	}
	after, err := th.s.standingNow(ctx, c, after)
	if err != nil {
		return err
	}
	if now, ok := combatantByID(after, moved.ID); ok { // the mover may squeeze where it landed
		moved = now
	}
	caught := []playdb.Combatant{moved}
	if trap.Spec.GetEffect().GetTargets() != rulesv1.TrapTargets_TRAP_TARGETS_MANUAL {
		caught = inArea(after, trap)
		if !slices.ContainsFunc(caught, func(o playdb.Combatant) bool { return o.ID == moved.ID }) {
			caught = append([]playdb.Combatant{moved}, caught...)
		}
	}
	return th.s.landTrap(ctx, c, trap, prev, ev, caught)
}

// after tells the streams about the traps the move changed, after the commit: the
// trap is public now, and the combat, its log and the pending damages changed.
func (th *trapHook) after(ctx context.Context, campaignID string, enc playdb.Encounter) {
	if th == nil || len(th.fired) == 0 {
		return
	}
	for _, ev := range th.fired {
		th.s.traps.TrapChanged(ctx, campaignID, ev.MapID, ev.PointID)
	}
	th.s.publishEncounterChanged(ctx, campaignID, enc)
	th.s.publishLogChanged(ctx, campaignID, enc.ID, true)
}

// noticeAfterMove is the passive notice of a player's character or its creature
// that ended a move on a map with traps (MR-035): after the commit, so the maps
// module sees the square the mover stands on now. A failure is logged and never
// fails the move.
func (s *Service) noticeAfterMove(ctx context.Context, campaignID string, enc playdb.Encounter, cs []playdb.Combatant, moved playdb.Combatant) {
	if s.traps == nil || enc.MapID == nil || enc.Status != statusActive || moved.Kind == kindNPC || !placed(moved) {
		return
	}
	looking, err := s.lookingFrom(ctx, nil, campaignID, enc, cs, moved)
	if err != nil {
		s.logger.ErrorContext(ctx, "play: cannot read the walls around a creature", "error", err)
	}
	ob := maplink.Observer{CharacterID: moved.CharacterID, At: squareOfCombatant(moved), Squares: looking}
	if isCreature(moved) {
		eyes, ok, err := s.roster.CreatureEyes(ctx, nil, campaignID, conv.OrZero(moved.MonsterKey))
		if err != nil {
			s.logger.ErrorContext(ctx, "play: cannot read a creature's senses after a move", "error", err)
			return
		}
		if !ok {
			return
		}
		ob.Creature = &eyes
	}
	if err := s.traps.Notice(context.WithoutCancel(ctx), campaignID, *enc.MapID, []maplink.Observer{ob}); err != nil {
		s.logger.ErrorContext(ctx, "play: cannot notice a trap after a move", "error", err)
	}
}

// lookingFrom are the squares a big creature looks from; nil for one square.
func (s *Service) lookingFrom(ctx context.Context, tx pgx.Tx, campaignID string, enc playdb.Encounter, cs []playdb.Combatant, who playdb.Combatant) ([]grid.Square, error) {
	space := spreadOf(cs, who, false)
	if space.Side <= 1 {
		return nil, nil
	}
	terrain, err := s.terrainOf(ctx, tx, campaignID, enc)
	if err != nil {
		return nil, err
	}
	return terrain.SeeingSquares(space), nil
}

// ---- the warning before stepping into a trap ----

// markKnownTraps marks, on the squares a player's character can reach, the ones a
// move to would run into an armed trap the character knows: the app asks "Isso entra
// no Fosso escondido. Mover assim mesmo?" first. The master is not warned, and a
// trap the character does not know is never marked (RN-10). For a long jump only the
// landing square counts: the jumper clears the squares in between.
func (s *Service) markKnownTraps(ctx context.Context, campaignID string, enc playdb.Encounter, who playdb.Combatant, ground grid.Terrain, from grid.Space, out *playv1.GetMoveOptionsResponse, jump bool) {
	if s.traps == nil || enc.MapID == nil || who.Kind == kindNPC || len(out.GetReachable()) == 0 {
		return
	}
	known, err := s.traps.KnownTraps(ctx, campaignID, *enc.MapID, who.CharacterID)
	if err != nil {
		s.logger.ErrorContext(ctx, "play: cannot read the traps the character knows", "error", err)
		return
	}
	ahead := moving.TrapsAhead(known, from)
	if len(ahead) == 0 {
		return
	}
	for _, r := range out.Reachable {
		moving.MarkTrapOnRoute(r, ahead, ground, from, jump)
	}
}
