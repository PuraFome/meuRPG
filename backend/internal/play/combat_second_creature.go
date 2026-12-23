package play

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seconddmg"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The second creature of a weapon cantrip in the combat (#868). Its damage is a pending damage of its own, whose cast_id
// is the id of the hit's pending damage and whose attack_key is the spell: a spell's damage, not the weapon's.

// secondAdds is what the hit's cantrip gives a second creature at the attacker's level, nil when the pending damage is no
// hit of such a cantrip.
func (s *Service) secondAdds(ctx context.Context, tx pgx.Tx, campaignID string, p playdb.PendingDamage, attacker playdb.Combatant) (*rules.CantripSecond, error) {
	if p.CastID != nil || p.Healing || p.TrapPointID != nil || !strings.Contains(p.AttackKey, "@") {
		return nil, nil
	}
	sheet, err := s.sheetOf(ctx, tx, campaignID, attacker)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(sheet.Attacks, func(a link.Attack) bool { return a.Key == p.AttackKey })
	if i < 0 || sheet.Attacks[i].CantripAdds == nil {
		return nil, nil
	}
	return sheet.Attacks[i].CantripAdds.Second, nil
}

// secondListOf is who may be picked, as the viewer v of the list sees the combat (the attacker's player, or the master for
// an NPC of theirs).
func secondListOf(enc playdb.Encounter, terrain grid.Terrain, cs []playdb.Combatant, v combatViewer, attacker playdb.Combatant, targetID string, within int) []*playv1.SecondCreature {
	f := seconddmg.Field{Theatre: isTheatre(enc), Terrain: terrain, WithinFt: within}
	if i := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == targetID }); i >= 0 && placed(cs[i]) {
		f.Target, f.Placed = squareOfCombatant(cs[i]), true
	}
	all := make([]seconddmg.Candidate, len(cs))
	for i, o := range cs {
		all[i] = seconddmg.Candidate{
			ID: o.ID, Label: o.Label, Ally: o.Side == attacker.Side, Player: o.Kind == kindPlayer || o.UserID != nil,
			Attacker: o.ID == attacker.ID, Target: o.ID == targetID, Defeated: o.Defeated, Seen: v.sees(o), Placed: placed(o),
		}
		if all[i].Placed {
			all[i].Square = squareOfCombatant(o)
		}
	}
	return seconddmg.List(f, all)
}

// secondViewerOf is the member whose eyes make the list: the attacker's player; false for an NPC of the master's.
func secondViewerOf(campaignID string, attacker playdb.Combatant) (authz.Membership, bool) {
	if attacker.UserID == nil {
		return authz.Membership{}, false
	}
	return authz.Membership{CampaignID: campaignID, UserID: *attacker.UserID, Role: authz.RolePlayer}, true
}

// addSecondCreatures puts on a hit's damage waiting for its roll who may take the cantrip's second damage, its dice and
// its distance. It goes to whoever reads the pending damage: the master and the attacker's player. A read that fails
// leaves the three out.
func (s *Service) addSecondCreatures(ctx context.Context, campaignID string, out *playv1.PendingDamage, p playdb.PendingDamage, cs []playdb.Combatant) {
	j := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == conv.OrZero(p.AttackerID) })
	if p.Status != pendingAwaitingRoll || j < 0 {
		return
	}
	if err := s.readSecondCreatures(ctx, campaignID, out, p, cs, cs[j]); err != nil {
		s.logger.WarnContext(ctx, "play: could not list the second creatures of a hit", "error", err)
	}
}

func (s *Service) readSecondCreatures(ctx context.Context, campaignID string, out *playv1.PendingDamage, p playdb.PendingDamage, cs []playdb.Combatant, attacker playdb.Combatant) error {
	adds, err := s.secondAdds(ctx, nil, campaignID, p, attacker)
	if err != nil || adds == nil {
		return err
	}
	enc, err := s.queries.GetEncounterByID(ctx, p.EncounterID)
	if err != nil {
		return fmt.Errorf("find the combat: %w", err)
	}
	v := combatViewer{master: true}
	if m, ok := secondViewerOf(campaignID, attacker); ok {
		if v, err = s.viewerFor(ctx, m, enc, cs); err != nil {
			return err
		}
	}
	terrain, err := s.terrainOf(ctx, nil, campaignID, enc)
	if err != nil {
		return err
	}
	out.SecondCreatures = secondListOf(enc, terrain, cs, v, attacker, p.TargetID, adds.WithinFt)
	out.SecondDice = &playv1.SecondDice{
		DiceCount: conv.Int32(adds.Count), DiceSides: conv.Int32(adds.Sides), Bonus: conv.Int32(adds.Bonus),
		DamageTypeKey: adds.DamageType, DamageTypePt: damageTypePT[adds.DamageType],
	}
	out.SecondWithinFt = conv.Int32(adds.WithinFt)
	return nil
}

// chooseSecond reads the second creature a damage roll names: one not on the list, for whatever reason, is refused as a
// combatant that does not exist, then the typed sum of its dice is checked. Nothing was rolled or spent yet. A held roll
// that is run again keeps what was picked and rolled when it was held, and is not judged again.
func (f *damageFlow) chooseSecond(ctx context.Context) error {
	typed, hasTyped := f.call.typedParts.byPart[seconddmg.PartKey]
	delete(f.call.typedParts.byPart, seconddmg.PartKey)
	if f.c.replay != nil {
		f.second = f.c.replay.second
		return nil
	}
	id := f.req.GetSecondTargetId()
	if id == "" {
		if hasTyped {
			return errSecondSum()
		}
		return nil
	}
	adds, err := f.s.secondAdds(ctx, f.c.tx, f.m.CampaignID, f.p, f.attacker)
	if err != nil {
		return err
	}
	if adds == nil {
		return errCombatantNotFound()
	}
	v := combatViewer{master: true}
	if m, ok := secondViewerOf(f.m.CampaignID, f.attacker); ok {
		v = f.c.viewer(m, f.cs)
	}
	terrain, err := f.s.terrainOf(ctx, f.c.tx, f.m.CampaignID, f.c.enc)
	if err != nil {
		return err
	}
	if !seconddmg.Listed(secondListOf(f.c.enc, terrain, f.cs, v, f.attacker, f.p.TargetID, adds.WithinFt), id) {
		return errCombatantNotFound()
	}
	who, _ := findCombatant(f.cs, id, combatViewer{master: true})
	f.second = &seconddmg.Roll{
		Target: id, Hidden: who.Hidden, DamageType: adds.DamageType,
		Count: conv.Int32(adds.Count), Sides: conv.Int32(adds.Sides), Bonus: conv.Int32(adds.Bonus),
	}
	return f.checkSecondSum(typed, hasTyped)
}

// checkSecondSum checks the typed sum of the second damage and keeps its dice as they came.
func (f *damageFlow) checkSecondSum(typed int, has bool) error {
	expr := f.second.Expr()
	physical := !f.call.in.inApp && expr.Count > 0
	if physical != has {
		return errSecondSum()
	}
	if !has {
		return nil
	}
	res, err := dice.Physical(expr, typed)
	if err != nil {
		return connect.NewError(connect.CodeInvalidArgument,
			fmt.Errorf("the typed sum of %q must be %d to %d", seconddmg.PartKey, expr.Count, expr.Count*expr.Sides))
	}
	rolled := f.second.With(res)
	f.second = &rolled
	return nil
}

func errSecondSum() error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(`typed_parts takes the "second" sum with a second creature and a physical roll, and only then`))
}

// rollSecond rolls the second damage in the app, once: a typed or a held roll came with its faces. It runs after the
// hit's own dice.
func (f *damageFlow) rollSecond() error {
	if f.second == nil || f.c.replay != nil || (!f.call.in.inApp && f.second.Count > 0) {
		return nil
	}
	expr := f.second.Expr()
	res := dice.Result{Expr: expr, Modifier: expr.Modifier, Total: expr.Modifier}
	if expr.Count > 0 {
		var err error
		if res, err = dice.Roll(f.s.roller, expr); err != nil {
			return fmt.Errorf("roll the second damage: %w", err)
		}
	}
	rolled := f.second.With(res)
	f.second = &rolled
	return nil
}

// landSecond opens the second creature's pending damage and lands its roll on it, as any damage lands.
func (f *damageFlow) landSecond(ctx context.Context) error {
	if f.second == nil || !slices.ContainsFunc(f.cs, func(c playdb.Combatant) bool { return c.ID == f.second.Target }) {
		return nil
	}
	spell, _, _ := strings.Cut(f.p.AttackKey, "@")
	row, err := f.c.q.InsertPendingDamage(ctx, playdb.InsertPendingDamageParams{
		EncounterID: f.c.enc.ID, AttackerID: &f.attacker.ID, TargetID: f.second.Target, AttackKey: spell, Status: pendingAwaitingRoll,
		DiceCount: f.second.Count, DiceSides: f.second.Sides, DiceBonus: f.second.Bonus, DamageType: f.second.DamageType,
		CreatedAt: f.c.now, CastID: &f.p.ID,
	})
	if err != nil {
		return fmt.Errorf("open the second creature's damage: %w", err)
	}
	f.second.Pending = row.ID
	f.out.made.Second = f.second
	// The landing reads the flow's roll: the second damage's stands in for the hit's.
	f.total, f.faces, f.rolledTotal, f.counted = int(f.second.Total), f.second.Faces, f.second.Total, nil
	f.roll.Physical = f.second.Physical
	return f.land(ctx, row)
}
