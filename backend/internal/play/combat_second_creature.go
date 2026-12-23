package play

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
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
	// Only a hit's damage still to be rolled: a damage that waits for a group's sum was rolled once already, and one hit
	// never gives two second damages.
	if p.CastID != nil || p.Status != pendingAwaitingRoll || p.Healing || p.TrapPointID != nil || !strings.Contains(p.AttackKey, "@") {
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

// secondListOf is who may be picked, among the creatures the list's reader sees (secondSight).
func secondListOf(enc playdb.Encounter, terrain grid.Terrain, cs []playdb.Combatant, sees func(playdb.Combatant) bool, attacker playdb.Combatant, targetID string, within int) []*playv1.SecondCreature {
	f := seconddmg.Field{Theatre: isTheatre(enc), Terrain: terrain, WithinFt: within}
	if i := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == targetID }); i >= 0 && placed(cs[i]) {
		f.Target, f.Placed = squareOfCombatant(cs[i]), true
	}
	all := make([]seconddmg.Candidate, len(cs))
	for i, o := range cs {
		all[i] = seconddmg.Candidate{
			ID: o.ID, Label: o.Label, Ally: o.Side == attacker.Side, Player: o.Kind == kindPlayer || o.UserID != nil,
			Attacker: o.ID == attacker.ID, Target: o.ID == targetID, Defeated: o.Defeated, Seen: sees(o), Placed: placed(o),
		}
		if all[i].Placed {
			all[i].Square = squareOfCombatant(o)
		}
	}
	return seconddmg.List(f, all)
}

// secondSight is whose eyes make the list and judge the choice, so that they never differ: the attacker's player's, built
// by viewer; an NPC is the master's, who has every creature.
func secondSight(campaignID string, attacker playdb.Combatant, viewer func(authz.Membership) (combatViewer, error)) (func(playdb.Combatant) bool, error) {
	if attacker.UserID == nil {
		return func(playdb.Combatant) bool { return true }, nil
	}
	v, err := viewer(authz.Membership{CampaignID: campaignID, UserID: *attacker.UserID})
	return v.sees, err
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
	sees, err := secondSight(campaignID, attacker, func(m authz.Membership) (combatViewer, error) { return s.viewerFor(ctx, m, enc, cs) })
	if err != nil {
		return err
	}
	terrain, err := s.terrainOf(ctx, nil, campaignID, enc)
	if err != nil {
		return err
	}
	out.SecondCreatures = secondListOf(enc, terrain, cs, sees, attacker, p.TargetID, adds.WithinFt)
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
	typed, hasTyped, rest := seconddmg.Take(f.call.typedParts.byPart)
	f.call.typedParts.byPart = rest
	if f.c.replay != nil {
		f.second = f.c.replay.second
		return nil
	}
	id := f.req.GetSecondTargetId()
	if id == "" {
		if hasTyped {
			return invalid("%w", seconddmg.ErrSum)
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
	sees, err := secondSight(f.m.CampaignID, f.attacker, func(m authz.Membership) (combatViewer, error) { return f.c.viewer(m, f.cs), nil })
	if err != nil {
		return err
	}
	terrain, err := f.s.terrainOf(ctx, f.c.tx, f.m.CampaignID, f.c.enc)
	if err != nil {
		return err
	}
	if !seconddmg.Listed(secondListOf(f.c.enc, terrain, f.cs, sees, f.attacker, f.p.TargetID, adds.WithinFt), id) {
		return errCombatantNotFound()
	}
	who, _ := combatantByID(f.cs, id)
	f.second = &seconddmg.Roll{
		Target: id, Hidden: who.Hidden, DamageType: adds.DamageType,
		Count: conv.Int32(adds.Count), Sides: conv.Int32(adds.Sides), Bonus: conv.Int32(adds.Bonus),
	}
	rolled, err := f.second.Typed(typed, hasTyped, f.call.in.inApp)
	if err != nil {
		return invalid("%w", err)
	}
	f.second = &rolled
	return nil
}

// rollSecond rolls the second damage in the app, once: a typed or a held roll came with its faces. It runs after the
// hit's own dice.
func (f *damageFlow) rollSecond() error {
	if f.second == nil || f.c.replay != nil || (!f.call.in.inApp && f.second.Count > 0) {
		return nil
	}
	rolled, err := f.second.Roll(f.s.roller)
	f.second = &rolled
	return err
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
	f.total, f.faces, f.rolledTotal, f.counted = int(f.second.Total), f.second.Faces, f.second.Total, f.second.Counted
	f.roll.Physical = f.second.Physical
	// The temporary hit points the hit took off this creature, before its own damage: that damage's "before" has none.
	f.out.made.TempBeforeSecond = slices.DeleteFunc(slices.Clone(f.c.tempCleared), func(t tempCleared) bool { return t.Combatant != f.second.Target })
	return f.land(ctx, row)
}
