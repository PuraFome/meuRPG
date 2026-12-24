package play

import (
	"context"
	"fmt"
	"slices"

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

// The second creature of a weapon cantrip (#868): its damage is pending on its own (cast_id the hit's, attack_key the spell).

// secondAdds is what the hit's cantrip gives a second creature at the attacker's level, nil for a hit of no such cantrip.
func (s *Service) secondAdds(ctx context.Context, tx pgx.Tx, campaignID string, p playdb.PendingDamage, attacker playdb.Combatant) (*rules.CantripSecond, error) {
	// Only a hit's damage still to be rolled: a damage that waits for a group's sum was rolled once already, and one hit
	// never gives two second damages.
	if p.CastID != nil || p.Status != pendingAwaitingRoll || p.Healing || p.TrapPointID != nil || rules.CantripSpellKey(p.AttackKey) == p.AttackKey {
		return nil, nil
	}
	adds, err := s.cantripAddsOf(ctx, tx, campaignID, p.AttackKey, attacker)
	if err != nil || adds == nil {
		return nil, err
	}
	return adds.Second, nil
}

// cantripAddsOf is what the cantrip of the attack line adds at the attacker's level now, nil for any other line.
func (s *Service) cantripAddsOf(ctx context.Context, tx pgx.Tx, campaignID, key string, attacker playdb.Combatant) (*rules.CantripAdds, error) {
	sheet, err := s.sheetOf(ctx, tx, campaignID, attacker)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(sheet.Attacks, func(a link.Attack) bool { return a.Key == key })
	if i < 0 {
		return nil, nil
	}
	return sheet.Attacks[i].CantripAdds, nil
}

// secondList is who may be picked, for the reading and for the check of the pick; a write passes its transaction, a
// read nil. down are the characters at 0 hit points, as their vitals say (downCharacters).
func (s *Service) secondList(ctx context.Context, tx pgx.Tx, campaignID string, enc playdb.Encounter, cs []playdb.Combatant, sees func(playdb.Combatant) bool, attacker playdb.Combatant, targetID string, within int) ([]*playv1.SecondCreature, error) {
	terrain, err := s.terrainOf(ctx, tx, campaignID, enc)
	if err != nil {
		return nil, err
	}
	down, err := s.downCharacters(ctx, tx, campaignID, cs)
	if err != nil {
		return nil, err
	}
	return secondListOf(enc, terrain, cs, down, sees, attacker, targetID, within), nil
}

// secondListOf is the standing creatures that may be picked, among those the list's reader sees (secondSight): one in
// down is at 0 hit points, as a defeated one is.
func secondListOf(enc playdb.Encounter, terrain grid.Terrain, cs []playdb.Combatant, down []string, sees func(playdb.Combatant) bool, attacker playdb.Combatant, targetID string, within int) []*playv1.SecondCreature {
	f := seconddmg.Field{Theatre: isTheatre(enc), Terrain: terrain, WithinFt: within}
	if i := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == targetID }); i >= 0 && placed(cs[i]) {
		f.Target, f.Placed = spaceOf(cs, cs[i]), true
	}
	all := make([]seconddmg.Candidate, len(cs))
	for i, o := range cs {
		all[i] = seconddmg.Candidate{
			ID: o.ID, Label: o.Label, Ally: o.Side == attacker.Side, Player: o.Kind == kindPlayer || o.UserID != nil,
			Attacker: o.ID == attacker.ID, Target: o.ID == targetID, Down: o.Defeated || slices.Contains(down, o.ID), Seen: sees(o), Placed: placed(o),
		}
		if all[i].Placed {
			all[i].Space = spaceOf(cs, o)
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
// its distance, and on a rolled one the dice it took (addTakenSecond). reads says the viewer is the master or the
// attacker's player. A read that fails leaves them out.
func (s *Service) addSecondCreatures(ctx context.Context, campaignID string, out *playv1.PendingDamage, p playdb.PendingDamage, cs []playdb.Combatant, reads bool) {
	if p.Status == pendingRolled || p.Status == pendingApplied {
		if reads {
			s.addTakenSecond(ctx, out, p)
		}
		return
	}
	j := slices.IndexFunc(cs, func(c playdb.Combatant) bool { return c.ID == conv.OrZero(p.AttackerID) })
	if p.Status != pendingAwaitingRoll || j < 0 {
		return
	}
	if err := s.readSecondCreatures(ctx, campaignID, out, p, cs, cs[j]); err != nil {
		s.logger.WarnContext(ctx, "play: could not list the second creatures of a hit", "error", err)
	}
}

// addTakenSecond says with the second dice that a rolled damage's roll also hurt a second creature, which the page cannot
// tell from anything else. Not who it was: the creature may have been hidden since.
func (s *Service) addTakenSecond(ctx context.Context, out *playv1.PendingDamage, p playdb.PendingDamage) {
	if p.CastID != nil || rules.CantripSpellKey(p.AttackKey) == p.AttackKey {
		return
	}
	rows, err := s.queries.ListCastPendingDamages(ctx, playdb.ListCastPendingDamagesParams{EncounterID: p.EncounterID, CastID: &p.ID})
	if err != nil {
		s.logger.WarnContext(ctx, "play: could not read the second damage of a hit", "error", err)
		return
	}
	if len(rows) > 0 {
		out.SecondDice = secondDice(rows[0].DiceCount, rows[0].DiceSides, rows[0].DiceBonus, rows[0].DamageType)
	}
}

func secondDice(count, sides, bonus int32, damageType string) *playv1.SecondDice {
	return &playv1.SecondDice{DiceCount: count, DiceSides: sides, Bonus: bonus, DamageTypeKey: damageType, DamageTypePt: damageTypePT[damageType]}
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
	out.SecondCreatures, err = s.secondList(ctx, nil, campaignID, enc, cs, sees, attacker, p.TargetID, adds.WithinFt)
	if err != nil {
		return err
	}
	out.SecondDice = secondDice(conv.Int32(adds.Count), conv.Int32(adds.Sides), conv.Int32(adds.Bonus), adds.DamageType)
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
	list, err := f.s.secondList(ctx, f.c.tx, f.m.CampaignID, f.c.enc, f.cs, sees, f.attacker, f.p.TargetID, adds.WithinFt)
	if err != nil {
		return err
	}
	if !seconddmg.Listed(list, id) {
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
	row, err := f.c.q.InsertPendingDamage(ctx, playdb.InsertPendingDamageParams{
		EncounterID: f.c.enc.ID, AttackerID: &f.attacker.ID, TargetID: f.second.Target, AttackKey: rules.CantripSpellKey(f.p.AttackKey), Status: pendingAwaitingRoll,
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

// rerollBoth is rerollLowDice for the hit's dice and the second creature's, which are of the same roll. It says whether
// any die was rolled again.
func (f *damageFlow) rerollBoth(atMost int, source string) (bool, error) {
	own, err := f.rerollLowDice(atMost, source)
	if err != nil {
		return false, err
	}
	two, err := f.second.Reroll(f.s.roller, atMost, source, f.countSecond)
	return own || two, err
}
