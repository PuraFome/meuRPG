package play

import (
	"context"
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/coverwire"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// combatantMoved: the square, the movement walked, the running start and the
// master's cover mark are as they were: a move, a jump (the movement a jump spent
// comes back) and the cover a move cleared. An event written before the tenths of
// a foot has nothing to put back.
func (u *undoer) combatantMoved(ctx context.Context, ev actionEvent) error {
	who, ok := u.find(ev.Actor)
	if ev.From == nil {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO, "this move cannot be undone")
	}
	if !ok {
		return nil
	}
	if err := u.moverBack(ctx, who, ev); err != nil {
		return err
	}
	if err := u.orderBack(ctx, ev); err != nil {
		return err
	}
	if err := carryRiderBack(ctx, u.c.q, who.ID, ev.From); err != nil { // a mount's rider goes back with it
		return err
	}
	if err := u.legendaryBack(ctx, ev); err != nil {
		return err
	}
	// Standing up from Prone also took the condition off (combat_standup.go).
	if ev.CondSet {
		if err := u.setConditionsBack(ctx, who.ID, ev.CondBefore); err != nil {
			return err
		}
	}
	if err := u.draggedBack(ctx, ev); err != nil {
		return err
	}
	// The offers the move made go with it. Only the move that is the last action
	// is undone, so they are all still pending: an answer comes after it, and has
	// to be undone first (which makes the offer wait again).
	if ev.MoveID != "" {
		if err := u.c.q.DeleteOpportunityOffersOfMove(ctx, ev.MoveID); err != nil {
			return fmt.Errorf("take the opportunity offers away: %w", err)
		}
	}
	return u.featureWindowsAway(ctx, ev)
}

// featureWindowsAway takes away the FEATURE windows the move opened that nobody answered (an answer is undone first).
func (u *undoer) featureWindowsAway(ctx context.Context, ev actionEvent) error {
	for _, id := range ev.FeatureWindows {
		if _, err := u.c.q.DeleteUnansweredFeatureWindow(ctx, playdb.DeleteUnansweredFeatureWindowParams{ID: id, EncounterID: u.c.enc.ID}); err != nil {
			return fmt.Errorf("take the feature windows away: %w", err)
		}
	}
	return nil
}

// draggedBack puts the creature the mover dragged along back where it stood (combat_drag.go).
func (u *undoer) draggedBack(ctx context.Context, ev actionEvent) error {
	if ev.Dragged == "" || ev.DraggedFrom == nil || !ev.DraggedFrom.Placed {
		return nil
	}
	if err := u.c.q.SetCombatantPlace(ctx, playdb.SetCombatantPlaceParams{
		ID: ev.Dragged, GridCol: &ev.DraggedFrom.Col, GridRow: &ev.DraggedFrom.Row, CoverMark: coverwire.OrNone(ev.DraggedFrom.Cover),
	}); err != nil {
		return fmt.Errorf("put back the dragged creature: %w", err)
	}
	return carryRiderBack(ctx, u.c.q, ev.Dragged, ev.DraggedFrom)
}

// moverBack puts the mover where it stood, with what it had walked and its cover mark.
func (u *undoer) moverBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	var col, row *int32
	if ev.From.Placed {
		col, row = &ev.From.Col, &ev.From.Row
	}
	cover := ev.From.Cover
	if cover == "" {
		cover = "none"
	}
	if err := u.c.q.SetCombatantMove(ctx, playdb.SetCombatantMoveParams{
		ID: who.ID, GridCol: col, GridRow: row, MovementUsedFt: ev.From.UsedDFt / undoDFtPerFt, MovementUsedDft: ev.From.UsedDFt, LastMoveDft: ev.From.LastDFt, CoverMark: cover,
	}); err != nil {
		return fmt.Errorf("put back the move: %w", err)
	}
	if ev.From.Airborne == nil {
		return nil
	}
	return putAirBack(ctx, u.c, map[string]bool{who.ID: *ev.From.Airborne})
}

// actionTaken: the economy and every state the action began come back, then what
// the resource it used spent, the hit points of a heal and the concentration a rage ended.
func (u *undoer) actionTaken(ctx context.Context, ev actionEvent) error {
	who, ok := u.find(ev.Actor)
	if !ok {
		return nil
	}
	if err := u.actionStatesBack(ctx, who, ev); err != nil {
		return err
	}
	if err := u.attackCounters(ctx, who, ev); err != nil {
		return err
	}
	if ev.Res != nil {
		if err := u.takeBackResource(ctx, ev, who); err != nil {
			return err
		}
	}
	if err := u.actionSpentBack(ctx, who, ev); err != nil {
		return err
	}
	return u.endedConcentrationBack(ctx, who, ev) // a rage ends the concentration it begins on
}

// actionStatesBack gives back the economy of the action, and the states and flags it
// set: the extra action, the rage or dodge it began, the Disengage, Step of the
// Wind's doubled jump and Action Surge.
func (u *undoer) actionStatesBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.setEconomy(ctx, who, ev.ActionBefore, ev.BonusBefore, ev.ReactionBefore, ev.DashedBefore); err != nil {
		return err
	}
	if ev.ExtraUsed {
		if err := u.giveExtraActionBack(ctx, who); err != nil {
			return err
		}
	}
	if ev.StateID != "" { // the state the action began: a rage, a dodge, a reckless attack
		if err := u.c.q.DeleteCombatantState(ctx, ev.StateID); err != nil {
			return fmt.Errorf("take the state off: %w", err)
		}
	}
	if err := u.statesBack(ctx, who, ev); err != nil { // a table's state the action began or ended
		return err
	}
	if err := u.c.q.SetCombatantDisengaged(ctx, playdb.SetCombatantDisengagedParams{ID: who.ID, Disengaged: ev.DisengagedBefore}); err != nil {
		return fmt.Errorf("put back the disengage: %w", err)
	}
	if ev.JumpDoubled {
		if err := u.c.q.SetCombatantJumpDoubled(ctx, playdb.SetCombatantJumpDoubledParams{ID: who.ID, JumpDoubled: ev.JumpDoubledBefore}); err != nil {
			return fmt.Errorf("put back the jump distance: %w", err)
		}
	}
	if err := u.c.q.SetCombatantActionSurged(ctx, playdb.SetCombatantActionSurgedParams{ID: who.ID, ActionSurged: ev.SurgedBefore}); err != nil {
		return fmt.Errorf("put back the action surge: %w", err)
	}
	return nil
}

// actionSpentBack gives back what the action spent: the points Slow Fall took off a
// fall, the use of a class resource, and the hit points a heal gave.
func (u *undoer) actionSpentBack(ctx context.Context, who playdb.Combatant, ev actionEvent) error {
	if err := u.fallCutsBack(ctx, ev); err != nil {
		return err
	}
	if len(ev.FallCuts) > 0 { // the monk's question about the fall the button closed
		if err := reopenWindows(ctx, u.c, ev.ClosedWindows); err != nil {
			return err
		}
	}
	if ev.Resource != "" && who.Kind == kindPlayer {
		if err := u.spendResourcesBack(ctx, who, ev.Resource, max(ev.PointsSpent, 1)); err != nil {
			return err
		}
	}
	if (ev.Heal || ev.TempTried) && ev.Before != nil {
		target := who
		if t, ok := u.find(ev.Target); ok && ev.Target != "" {
			target = t // a healing action that went to an ally
		}
		return u.putCreatureOrVitals(ctx, target, *ev.Before, ev.DeathBefore)
	}
	return u.channelBack(ctx, ev.Channel)
}

// channelBack takes back what a Channel Divinity action did: the hit points Preserve Life gave and the effect
// Turn Undead put on the undead.
func (u *undoer) channelBack(ctx context.Context, ch *channelEvent) error {
	if ch == nil {
		return nil
	}
	for _, h := range ch.Heals {
		target, ok := u.find(h.Target)
		if !ok || h.Before == nil {
			continue
		}
		if err := u.putCreatureOrVitals(ctx, target, *h.Before, h.DeathBefore); err != nil {
			return err
		}
	}
	for _, id := range ch.Effects {
		if err := u.c.q.DeleteLastingEffect(ctx, id); err != nil {
			return fmt.Errorf("take the turned effect away: %w", err)
		}
	}
	return u.s.refreshCombatants(ctx, u.c, ch.Targets...)
}
