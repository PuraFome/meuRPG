package play

import (
	"context"
	"fmt"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/vitalsdiff"
)

// The master's hand on a player's character, whose hit points are its vitals', and the log line of a correction.

// adjustCharacter is adjustHitPointsWrite for a player's character. The dead keep their numbers.
func (s *Service) adjustCharacter(ctx context.Context, c *combatTx, target playdb.Combatant, call adjustHitPointsCall) (any, error) {
	made := actionEvent{Round: c.enc.Round, Secret: target.Hidden, Actor: target.ID, OfSheet: true, Mode: call.mode, Amount: call.amount}
	c.characterID = &target.CharacterID
	dead, err := s.isDead(ctx, c.tx, c.session.CampaignID, target)
	if err != nil || dead {
		return made, err
	}
	now, err := s.vitals.GetVitalsTx(ctx, c.tx, c.session.CampaignID, target.CharacterID)
	if err != nil {
		return nil, err
	}
	after, err := s.handOnVitals(ctx, c, target, now, call, &made)
	if err == nil && call.temp != nil {
		_, after, err = s.vitalsOf(ctx, c, target.CharacterID, &playv1.AdjustCharacterVitalsRequest{HitPointsTemporary: call.temp})
	}
	if err != nil {
		return nil, err
	}
	before, left := hpStateOf(now), hpStateOf(after)
	made.Before, made.After, made.ConcentrationDC = &before, &left, call.saveDC(target, before, left)
	made.Delta, made.LineHP, made.Beast = lineNumbers(before, left, true)
	if made.DeathBefore == nil && !before.same(left) {
		made.DeathBefore = deathOf(target)
	}
	c.hints.tell(c.session.CampaignID, vitalsHint(after))
	return made, touch(ctx, c)
}

// handOnVitals makes the change and answers the vitals it left. A damage goes the road of an applied damage with no
// attack behind it (the amount as typed: no resistance, no dealer); at 0 hit points it is no blow and changes nothing.
// The combatant's id stands for the pending damage in what the damage opens and ends, for the undo to find it.
func (s *Service) handOnVitals(ctx context.Context, c *combatTx, target playdb.Combatant, now *playv1.CharacterVitals, call adjustHitPointsCall, made *actionEvent) (*playv1.CharacterVitals, error) {
	switch {
	case call.mode == adjustHeal:
		_, healed, err := s.healCombatant(ctx, c, target, call.amount)
		return healed, err
	case call.mode == adjustSet:
		return s.setHitPoints(ctx, c, target, now, call.amount)
	case call.mode != adjustDamage || vitalsdiff.IsDown(now):
		return now, nil
	}
	f := &applyDamageFlow{s: s, c: c, out: &applyDamageOut{}, target: target, amount: call.amount, now: now, made: *made}
	if err := f.land(ctx); err != nil {
		return nil, err
	}
	*made = f.made
	if err := s.afterDamageTaken(ctx, c, target, call.amount, made.Before, made.After); err != nil {
		return nil, err
	}
	return f.out.vitals, s.afterDamage(ctx, c, target, damageLanded{pending: playdb.PendingDamage{ID: target.ID}, hit: damageHit{
		Target: target.ID, Amount: call.amount, Applied: true, Before: made.Before, After: made.After,
		ConcentrationDC: call.saveDC(target, *made.Before, *made.After),
	}})
}

// setHitPoints writes the exact current hit points, the beast's in a beast form. To 0 it falls like any drop, from
// 0 it wakes (changeVitals).
func (s *Service) setHitPoints(ctx context.Context, c *combatTx, target playdb.Combatant, now *playv1.CharacterVitals, amount int32) (*playv1.CharacterVitals, error) {
	form, most, req := now.GetWildShape(), now.GetHitPointsMax(), &playv1.AdjustCharacterVitalsRequest{HitPointsCurrent: &amount}
	if form != nil {
		most, req = form.GetHitPointsMax(), &playv1.AdjustCharacterVitalsRequest{WildShapeHitPointsCurrent: &amount}
	}
	if amount > most {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("hit_points must be 0 to %d", most))
	}
	_, after, err := s.vitalsOf(ctx, c, target.CharacterID, req)
	if err == nil && form != nil && amount == 0 {
		after, err = s.beastFalls(ctx, c, target, form.GetBeastKey(), 0, endedByMaster)
	}
	if err != nil {
		return nil, err
	}
	was, left := hpStateOf(now), hpStateOf(after)
	if err := s.afterDamageTaken(ctx, c, target, 0, &was, &left); err != nil { // a fall ends a rage
		return nil, err
	}
	return after, s.endConcentrationOfDown(ctx, c, target, left)
}

// lineNumbers are what the log says of a correction of a character: the change and the current hit points of the pool
// corrected, with its beast when it is a beast form's (0 when the beast fell). inBeast says the beast's pool was the one.
func lineNumbers(before, after hpState, inBeast bool) (delta, shown int32, beast string) {
	if !inBeast || before.Shape == nil {
		return after.HP - before.HP, after.HP, ""
	}
	if after.Shape != nil {
		shown = after.Shape.HP
	}
	return shown - before.Shape.HP, shown, before.Shape.Beast
}

// hitPointsLine is the handler of the master's correction: a creature's line is his alone, a character's is for the
// table, without its numbers for whoever does not play it (fillHitPoints).
func hitPointsLine(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.kind, entry.masterOnly = playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED, !entry.ev.OfSheet
	return true
}

// tellCorrection has the log's readers read the line of a correction, after the commit.
func (s *Service) tellCorrection(h *hints, campaignID, encounterID string, players bool) {
	h.after(func(ctx context.Context, say sayFn) {
		s.sayLogChange(ctx, say, campaignID, encounterID, players, false)
	})
}

// fillSheetPoints writes the numbers of a sheet's line, and the beast they are of, for the master and the character's
// player alone (RN-10).
func (e *logEntry) fillSheetPoints(c *logViewing, out *playv1.CombatLogEntry) bool {
	if !c.v.master && !c.v.owns(c.target) {
		return true
	}
	out.HitPointsDelta, out.HitPointsAfter = e.ev.Delta, &e.ev.LineHP
	if e.ev.Beast != "" {
		out.Key, out.KeyNamePt = e.ev.Beast, c.names.contentName(c.ctx, e.ev.Beast)
	}
	return true
}
