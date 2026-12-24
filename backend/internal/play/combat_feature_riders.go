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
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/riders"
)

// The push, the pull or the lasting effect a feature offers on a hit (#869): the store's side of play/riders.

// errRiderOver is the one refusal of an offer that no longer counts or is not the caller's.
func errRiderOver() error {
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_HIT_RIDER_OVER, "the offer no longer counts")
}

func riderRow(r playdb.HitRider) riders.Row {
	return riders.Row{
		Attacker: r.AttackerID, Target: r.TargetID, Key: conv.OrZero(r.ActionKey), Turn: conv.OrZero(r.TurnKey),
		Pending: conv.OrZero(r.PendingID), Choice: conv.OrZero(r.Choice), Used: r.Used,
	}
}

func riderRows(rows []playdb.HitRider) (out []riders.Row) {
	for _, r := range rows {
		out = append(out, riderRow(r))
	}
	return out
}

// offerFeatureRiders opens the offers of a hit whose damage landed. A cast's damages (a second creature's too), a
// trap's and one of no attacker offer none.
func (s *Service) offerFeatureRiders(ctx context.Context, c *combatTx, target playdb.Combatant, d damageLanded) error {
	if d.attacker == "" || d.pending.CastID != nil || d.pending.TrapPointID != nil {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	attacker, ok := combatantByID(cs, d.attacker)
	if !ok {
		return nil
	}
	player := c.viewer(authz.Membership{CampaignID: c.session.CampaignID, UserID: conv.OrZero(attacker.UserID)}, cs) // no role: a player's view
	after := d.hit.After
	if !riders.Opens(riders.Hit{
		Player: attacker.UserID != nil, SameSide: attacker.Side == target.Side, Seen: player.sees(target),
		Down: target.Defeated || (after != nil && (after.HP == 0 || after.Defeated)),
	}) {
		return nil
	}
	sheet, err := s.sheetOf(ctx, c.tx, c.session.CampaignID, attacker)
	if err != nil || len(sheet.Traits.HitRiders) == 0 {
		return err
	}
	rows, err := c.q.ListHitRiders(ctx, c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the riders: %w", err)
	}
	turn, attack := turnKey(c.enc), riders.AttackOf(sheet.Attacks, d.key)
	for _, r := range riders.Offered(sheet.Traits.HitRiders, attack, riderRows(rows), attacker.ID, turn) {
		if err := c.q.InsertFeatureHitRider(ctx, playdb.InsertFeatureHitRiderParams{
			EncounterID: c.enc.ID, AttackerID: attacker.ID, TargetID: target.ID, Round: c.enc.Round, CreatedAt: c.now,
			ActionKey: &r.Source, PendingID: &d.pending.ID, TurnKey: &turn,
		}); err != nil {
			return fmt.Errorf("offer the hit rider: %w", err)
		}
	}
	return nil
}

// featureLive is the attacker and the target of a feature's offer that still counts: open, of this turn, on two
// creatures still in the fight and not defeated (cs holds none that was dismissed), the target one the viewer sees. The reading and
// the answer both ask here.
func featureLive(enc playdb.Encounter, v combatViewer, r playdb.HitRider, cs []playdb.Combatant) (attacker, target playdb.Combatant, live bool) {
	attacker, okA := combatantByID(cs, r.AttackerID)
	target, okT := combatantByID(cs, r.TargetID)
	return attacker, target, okA && okT && riderRow(r).Live(turnKey(enc)) && !attacker.Defeated && !target.Defeated && v.sees(target)
}

// featureRidersOf reads the riders of the attackers with an open feature's offer of the turn; an unread sheet lists none.
func (s *Service) featureRidersOf(ctx context.Context, m authz.Membership, d *encounterData) map[string][]link.HitRider {
	d.featureText = s.featureTexts(ctx, m)
	out := map[string][]link.HitRider{}
	for _, r := range d.riders {
		a, ok := combatantByID(d.cs, r.AttackerID)
		if _, done := out[r.AttackerID]; done || !ok || r.Kind != riders.Feature || !riderRow(r).Live(turnKey(d.enc)) {
			continue
		}
		if sheet, err := s.sheetOf(ctx, nil, m.CampaignID, a); err == nil {
			out[a.ID] = sheet.Traits.HitRiders
		}
	}
	return out
}

// featureOffers are the features' offers the viewer reads.
func (d *encounterData) featureOffers(v combatViewer) (out []*playv1.HitRiderOffer) {
	for _, r := range d.riders {
		a, t, live := featureLive(d.enc, v, r, d.cs)
		i := slices.IndexFunc(d.featureRiders[a.ID], func(x link.HitRider) bool { return x.Source == conv.OrZero(r.ActionKey) })
		if r.Kind == riders.Feature && i >= 0 && v.mayAnswer(r.Kind, a) && live {
			rider := d.featureRiders[a.ID][i]
			out = append(out, d.offerText(riders.Offer(r.ID, riderRow(r), rider, riderRows(d.riders)), v, rider, a, t))
		}
	}
	return out
}

func (s *Service) featureCallOf(ctx context.Context, c *combatTx, m authz.Membership, row playdb.HitRider, attacker playdb.Combatant, msg *playv1.UseHitRiderRequest) (*riders.Call, error) {
	sheet, err := s.sheetOf(ctx, c.tx, m.CampaignID, attacker)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(sheet.Traits.HitRiders, func(x link.HitRider) bool { return x.Source == conv.OrZero(row.ActionKey) })
	if i < 0 {
		return nil, errRiderOver()
	}
	f, ok := riders.CallOf(sheet.Traits.HitRiders[i], msg.GetChoice(), msg.DistanceFt)
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the choice or the distance is not one this offer has"))
	}
	return f, nil
}

// applyFeature applies the answer: nothing for a refusal; else the save the rider asks, the move and the spending.
func (s *Service) applyFeature(ctx context.Context, c *combatTx, m authz.Membership, cs []playdb.Combatant, row playdb.HitRider, attacker, target playdb.Combatant, f *riders.Call, re *riderEvent) error {
	re.SourceName = f.Rider.NamePT
	against, err := s.featureAgainst(ctx, c, f.Rider, target, re)
	if err != nil {
		return err
	}
	if f.Choice == choiceDecline {
		return nil
	}
	if riders.OncePerTurn(f.Rider) {
		closed, err := c.q.CloseHitRidersOfTurn(ctx, playdb.CloseHitRidersOfTurnParams{EncounterID: c.enc.ID, AttackerID: attacker.ID, ActionKey: row.ActionKey, TurnKey: row.TurnKey})
		if err != nil {
			return fmt.Errorf("close the other offers of the turn: %w", err)
		}
		re.Closed = closed
	}
	re.Result = riderApplied
	if ability := f.Ability(); ability != "" {
		re.DC = conv.Int32(f.Rider.SaveDC)
		saved, err := s.rollRiderSave(ctx, c, m, cs, target, ability, against, re.DC, re)
		if err != nil {
			return err
		}
		if saved {
			re.Result = riderSaved
			return nil
		}
		re.Result = riderFailed
	}
	if f.Rider.EffectKey != "" {
		return s.applyFeatureEffect(ctx, c, cs, row, attacker, target, f.Rider, re)
	}
	terrain, err := s.terrainOf(ctx, c.tx, c.session.CampaignID, c.enc)
	if err != nil {
		return err
	}
	p := &pusher{
		s: s, c: c, cs: slices.Clone(cs), terrain: terrain, rider: forcedRider{PushFeet: f.Feet}, source: attacker,
		pull: f.Choice == riders.Pull, noMap: isTheatre(c.enc) || !placed(attacker),
	}
	if re.Pushed, err = p.push(ctx, target); err != nil {
		return err
	}
	return p.enterZones(ctx)
}
