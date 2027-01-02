package play

import (
	"context"
	"errors"
	"fmt"
	"math"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/vitalsdiff"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
)

// The master's hand on a combatant's hit points (AdjustCombatantHitPoints). The call reads the request, runs the
// transaction (find the combatant, work out the hit points, write them) and answers with the encounter. A player's
// character has them in its vitals (adjustCharacter). The order is pinned by the golden of
// combat_adjust_hp_golden_test.go.

// The ways the master changes hit points; the event keeps the word.
const (
	adjustDamage = "damage"
	adjustHeal   = "heal"
	adjustSet    = "set"
)

// adjustHitPointsCall is what AdjustCombatantHitPoints reads from its request, checked.
type adjustHitPointsCall struct {
	key, encounterID, combatantID string
	// mode and amount are the change of the hit points, and temp the temporary hit points to set; the
	// mode is empty when the request only sets the temporary ones.
	mode   string
	amount int32
	temp   *int32
}

// readAdjustHitPointsCall reads the request, in the order the answers are given: the ids, the change.
func readAdjustHitPointsCall(req *playv1.AdjustCombatantHitPointsRequest) (adjustHitPointsCall, error) {
	var call adjustHitPointsCall
	var err error
	if call.key, call.encounterID, err = parseCall(req.GetIdempotencyKey(), req.GetEncounterId()); err != nil {
		return call, err
	}
	if call.combatantID, err = parseCombatID(req.GetCombatantId(), "combatant"); err != nil {
		return call, err
	}
	call.mode, call.amount = adjustChangeOf(req)
	call.temp = req.HitPointsTemporary
	return call, call.check()
}

// adjustChangeOf is the way and the number the request changes the hit points by.
func adjustChangeOf(req *playv1.AdjustCombatantHitPointsRequest) (mode string, amount int32) {
	switch change := req.GetChange().(type) {
	case *playv1.AdjustCombatantHitPointsRequest_Damage:
		return adjustDamage, change.Damage
	case *playv1.AdjustCombatantHitPointsRequest_Heal:
		return adjustHeal, change.Heal
	case *playv1.AdjustCombatantHitPointsRequest_HitPoints:
		return adjustSet, change.HitPoints
	}
	return "", 0
}

// check refuses a request that changes nothing or by a number out of range.
func (call adjustHitPointsCall) check() error {
	switch {
	case call.mode == "" && call.temp == nil:
		return connect.NewError(connect.CodeInvalidArgument, errors.New("set damage, heal, hit_points or hit_points_temporary"))
	case call.mode != "" && (call.amount < 0 || call.amount > maxHitPointChange):
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("%s must be 0 to %d", call.mode, maxHitPointChange))
	case call.temp != nil && (*call.temp < 0 || *call.temp > maxTempHitPoints):
		return connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("hit_points_temporary must be 0 to %d", maxTempHitPoints))
	}
	return nil
}

// AdjustCombatantHitPoints implements playv1connect.CombatServiceHandler.
func (s *Service) AdjustCombatantHitPoints(
	ctx context.Context,
	req *connect.Request[playv1.AdjustCombatantHitPointsRequest],
) (*connect.Response[playv1.AdjustCombatantHitPointsResponse], error) {
	m, err := authz.RequireCampaignRole(ctx, req.Msg.GetCampaignId(), authz.RoleMaster)
	if err != nil {
		return nil, err
	}
	call, err := readAdjustHitPointsCall(req.Msg)
	if err != nil {
		return nil, err
	}
	res, err := s.write(ctx, combatWrite{m: m, key: call.key, hash: idem.Hash(req.Msg), kind: eventHitPointsAdjusted, encounterID: call.encounterID}, func(c *combatTx) (any, error) {
		return s.adjustHitPointsWrite(ctx, c, m, call)
	})
	if err != nil {
		return nil, s.dbError(ctx, "adjust a combatant's hit points", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.publishChangedWithEnd(ctx, m.CampaignID, d, res.released, call.combatantID)
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, res.event != nil && !res.event.Secret) // a creature's line is the master's
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&playv1.AdjustCombatantHitPointsResponse{Encounter: out, ConcentrationDc: askedOfEvent(res)}), nil
}

// adjustHitPointsWrite is the transaction: the checks, the change and its event. It answers the event the
// write stores.
func (s *Service) adjustHitPointsWrite(ctx context.Context, c *combatTx, m authz.Membership, call adjustHitPointsCall) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	target, err := findCombatant(cs, call.combatantID, viewerOf(m))
	if err != nil {
		return nil, err
	}
	if !holdsHP(target) {
		return s.adjustCharacter(ctx, c, target, call)
	}
	after, err := hitPointsAfter(target, call)
	if err != nil {
		return nil, err
	}
	if err := c.q.SetCombatantHitPoints(ctx, playdb.SetCombatantHitPointsParams{ID: target.ID, HpCurrent: &after.HP, HpTemp: &after.Temp, Defeated: after.Defeated}); err != nil {
		return nil, fmt.Errorf("save the hit points: %w", err)
	}
	if call.mode == adjustDamage { // the master's damage wakes as any other; his set and heal are no damage
		woken := target
		if err := s.endEffectsOnDamage(ctx, c, &woken, call.amount, ""); err != nil {
			return nil, err
		}
	}
	if err := s.endConcentrationOfDown(ctx, c, target, after, target.ID); err != nil {
		return nil, err
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	before := hpOf(target)
	c.characterID = &target.CharacterID
	return actionEvent{
		Round: c.enc.Round, Secret: true, Actor: target.ID, Mode: call.mode, Amount: max(call.amount, 0),
		Delta: after.HP - before.HP, ConcentrationDC: call.saveDC(target, before, after),
		Before: &before, After: &after,
	}, nil
}

// saveDC is the concentration save the change leaves to ask, none at 0 hit points, where it is over already.
func (call adjustHitPointsCall) saveDC(target playdb.Combatant, before, after hpState) int32 {
	if target.ConcentrationSpell == nil || after.HP == 0 {
		return 0
	}
	return vitalsdiff.SaveDC(vitalsdiff.HandTaken(call.mode == adjustDamage, call.mode == adjustHeal, call.amount,
		vitalsdiff.Pool{HP: before.HP, Temp: before.Temp}, vitalsdiff.Pool{HP: after.HP, Temp: after.Temp}))
}

// endConcentrationOfDown ends the concentration of a combatant the change brought to 0 hit points: it
// is unconscious and stops concentrating with no save (SRD 5.1, "Duration"), the same end a damage to
// 0 has (endConcentrationAtZero), with the effects, the creatures and the log line that follow. The
// event is written before the adjustment's own, filed under group (the combatant of a creature's correction, the id
// of a character's), and the undo of the adjustment takes it back.
func (s *Service) endConcentrationOfDown(ctx context.Context, c *combatTx, target playdb.Combatant, after hpState, group string) error {
	if after.HP > 0 || target.ConcentrationSpell == nil {
		return nil
	}
	return s.endConcentrationAtZero(ctx, c, target, group)
}

// adjustCharacter is adjustHitPointsWrite for a player's character. The dead keep their numbers.
func (s *Service) adjustCharacter(ctx context.Context, c *combatTx, target playdb.Combatant, call adjustHitPointsCall) (any, error) {
	made := actionEvent{Round: c.enc.Round, Secret: target.Hidden, Actor: target.ID, OfSheet: true, Pending: newGroup(), Mode: call.mode, Amount: call.amount}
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
	if made.DeathBefore == nil && !before.same(left) {
		made.DeathBefore = deathOf(target)
	}
	c.hints.tell(c.session.CampaignID, vitalsHint(after, vitalsdiff.NumbersOf(now).HitPoints() != vitalsdiff.NumbersOf(after).HitPoints()))
	return made, touch(ctx, c)
}

// handOnVitals makes the change and answers the vitals it left. A damage goes the road of an applied damage with no
// attack behind it (the amount as typed: no resistance, no dealer); at 0 hit points it is no blow and changes nothing.
// made.Pending stands for the pending damage in what the correction opens and ends, for its undo to take back that alone.
func (s *Service) handOnVitals(ctx context.Context, c *combatTx, target playdb.Combatant, now *playv1.CharacterVitals, call adjustHitPointsCall, made *actionEvent) (*playv1.CharacterVitals, error) {
	switch {
	case call.mode == adjustHeal:
		_, healed, err := s.healCombatant(ctx, c, target, call.amount)
		return healed, err
	case call.mode == adjustSet:
		return s.setHitPoints(ctx, c, target, now, call.amount, made.Pending)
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
	return f.out.vitals, s.afterDamage(ctx, c, target, damageLanded{pending: playdb.PendingDamage{ID: made.Pending}, hit: damageHit{
		Target: target.ID, Amount: call.amount, Applied: true, Before: made.Before, After: made.After,
		ConcentrationDC: call.saveDC(target, *made.Before, *made.After),
	}})
}

// setHitPoints writes the exact current hit points, the beast's in a beast form. To 0 it falls like any drop, from
// 0 it wakes (changeVitals).
func (s *Service) setHitPoints(ctx context.Context, c *combatTx, target playdb.Combatant, now *playv1.CharacterVitals, amount int32, pending string) (*playv1.CharacterVitals, error) {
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
	return after, s.endConcentrationOfDown(ctx, c, target, left, pending)
}

// hitPointsLine is the handler of the master's correction: a creature's line is his alone, a character's is for the
// table, without its numbers for whoever does not play it (fillSheetPoints).
func hitPointsLine(_ *logBuilder, _ playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.kind, entry.masterOnly = playv1.CombatLogKind_COMBAT_LOG_KIND_HIT_POINTS_ADJUSTED, !entry.ev.OfSheet
	return true
}

// fillSheetPoints writes the numbers of a sheet's line, and the beast they are of, for the master and the character's
// player alone (RN-10). A creature's line has its own (fillHitPoints).
func (e *logEntry) fillSheetPoints(c *logViewing, out *playv1.CombatLogEntry) bool {
	if !e.ev.OfSheet {
		return e.fillHitPoints(c, out)
	}
	if e.ev.Before == nil || !c.v.readsHitPointsOf(c.target) { // nothing before: the dead, whom nothing changes
		return true
	}
	was, now := e.ev.Before.HP, e.ev.After.HP
	if form := e.ev.Before.Shape; form != nil { // the pool corrected is the beast's, at 0 when it fell
		was, now = form.HP, 0
		if left := e.ev.After.Shape; left != nil {
			now = left.HP
		}
		out.Key, out.KeyNamePt = form.Beast, c.names.contentName(c.ctx, form.Beast)
	}
	if was == now && e.ev.Before.Temp != e.ev.After.Temp {
		was, now, out.TemporaryPoints = e.ev.Before.Temp, e.ev.After.Temp, true
	}
	out.HitPointsDelta, out.HitPointsAfter = now-was, &now
	return true
}

// hitPointsAfter works out the hit points the request leaves.
func hitPointsAfter(target playdb.Combatant, call adjustHitPointsCall) (hpState, error) {
	hp, tmp, hpMax := int(conv.OrZero(target.HpCurrent)), int(conv.OrZero(target.HpTemp)), int(conv.OrZero(target.HpMax))
	amount := int(call.amount)
	switch call.mode {
	case adjustDamage:
		dmg := combat.ApplyDamage(hp, tmp, amount)
		hp, tmp = dmg.HP, dmg.TempHP
	case adjustHeal:
		hp = combat.ApplyHeal(hp, hpMax, amount).HP
	case adjustSet:
		if amount > hpMax {
			return hpState{}, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("hit_points must be 0 to %d", hpMax))
		}
		hp = amount
	}
	if call.temp != nil {
		tmp = int(*call.temp)
	}
	return hpState{HP: clamp32(hp, 0, math.MaxInt32), Temp: clamp32(tmp, 0, math.MaxInt32), Defeated: hp == 0}, nil
}

// The most damage or healing the master types for a combatant, and the most
// temporary hit points (as for a character's vitals).
const (
	maxHitPointChange = 9999
	maxTempHitPoints  = 999
)
