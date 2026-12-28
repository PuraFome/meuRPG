package play

import (
	"context"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/reach"
	"github.com/PuraFome/meuRPG/backend/internal/play/shaping"
)

// castPlan is a cast once checked: who, what, with which slot.
type castPlan struct {
	mend   *link.Creature // the creature Mending mends, nil for none
	g      castGuard
	osp    link.OutsideSpell
	spell  string
	ritual bool
	slot   *slotRef
	// grant is the granted_spell effect the cast goes through; nil for a spell of the
	// character's classes. A cast with a grant and no slot spends a use of the grant's resource.
	grant   *link.OutsideGrant
	minutes int
	in      rollInput
	rolled  bool
	pick    *playv1.SummonChoice
	// ability is the ability an Enhance Ability is cast for (ability_key).
	ability string
	row     playdb.SpellCast
	// beyond marks, by position of g.targets, the targets the player says are beyond the spell's reach.
	beyond reach.Marks
}

// planCast checks the spell and the slot against the caster's sheet: the spell is one
// it can cast, the slot a free one of at least the spell's level, the ritual one the
// caster's class casts as a ritual, and works out how long the casting takes
// (SRD 5.1, "Rituals" and "Casting Time").
func (s *Service) planCast(ctx context.Context, c *combatTx, m authz.Membership, g castGuard, req castRequest, in *playv1.SpellSlot) (castPlan, error) {
	spellKey, ritual := req.spell, req.ritual
	slotLevel := int(in.GetLevel())
	osp, err := s.roster.OutsideSpell(ctx, c.tx, m.CampaignID, g.caster.ID, spellKey, slotLevel)
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return castPlan{}, badCast("spell_key is not one of the caster's spells")
		}
		return castPlan{}, err
	}
	plan := castPlan{g: g, osp: osp, spell: spellKey, ritual: ritual}
	if req.grantedBy != "" {
		return s.planGranted(ctx, c, m, plan, req.grantedBy, in)
	}
	switch {
	case ritual:
		err = plan.planRitual()
	case !osp.Prepared:
		err = badCast("spell_key is not one of the caster's spells")
	case osp.Spell.Level == 0:
		err = plan.planCantrip(in)
	default:
		err = plan.planSlotted(in)
	}
	return plan, err
}

// planGranted plans a cast through a granted_spell effect. The spell is cast at the grant's cast level (its own
// when it sets none) with no slot, spending a use of the grant's resource unless it is at will; with a slot it is
// the grant's only if it allows one, and nothing is spent but the slot. A grant that is only for rituals casts as
// a ritual and nothing else.
func (s *Service) planGranted(ctx context.Context, c *combatTx, m authz.Membership, plan castPlan, source string, in *playv1.SpellSlot) (castPlan, error) {
	i := slices.IndexFunc(plan.osp.Grants, func(g link.OutsideGrant) bool { return g.Source == source })
	if i < 0 {
		return plan, badCast("granted_by is not a grant of this spell")
	}
	grant := plan.osp.Grants[i]
	plan.grant = &grant
	if err := plan.checkGrantMode(grant); err != nil {
		return plan, err
	}
	level := plan.osp.Spell.Level
	readAt := grant.LevelOr(level)
	if in != nil && !plan.ritual && !plan.osp.FeatureSummon { // a slot casts it at the slot's level
		readAt = int(in.GetLevel())
	}
	sp, err := s.roster.GrantedCombatSpell(ctx, c.tx, m.CampaignID, plan.g.caster.ID, plan.spell, source, readAt, "")
	if err != nil {
		return plan, err
	}
	plan.osp.Spell = sp
	switch {
	case plan.ritual:
		if !plan.osp.Ritual {
			return plan, errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_NOT_A_RITUAL, "this spell does not have the ritual tag")
		}
		plan.minutes = plan.osp.RitualMinutes
	case in != nil && sp.FeatureSummon: // the slot pays in place of the use (#874)
		plan.slot, plan.minutes = &slotRef{Level: in.GetLevel(), Pact: in.GetPact()}, plan.osp.CastMinutes
		return plan, slotPays(sp.SlotMinLevel, in, grant.UsesLeft, grant.Cost)
	case in != nil:
		err = plan.planGrantedSlot(grant, level, in)
		return plan, err
	default:
		plan.minutes = plan.osp.CastMinutes
	}
	if !grant.Ready {
		return plan, errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_NO_USES, "the grant has no use left")
	}
	return plan, nil
}

// checkGrantMode refuses a cast the grant does not allow: a summoning spell (except a feature's summon, which only
// its grant casts), or a ritual cast against a grant that is (or is not) for rituals only.
func (p *castPlan) checkGrantMode(grant link.OutsideGrant) error {
	if p.osp.Effect == link.EffectSummon && !p.osp.FeatureSummon {
		return badCast("a summoning spell is cast with the character's classes, not through a grant")
	}
	if p.ritual != grant.RitualOnly {
		if grant.RitualOnly {
			return badCast("this grant casts the spell only as a ritual")
		}
		return badCast("this grant does not cast the spell as a ritual")
	}
	return nil
}

// planGrantedSlot plans a granted spell cast with a slot, when the grant allows one: the slot
// spends no use of the grant.
func (p *castPlan) planGrantedSlot(grant link.OutsideGrant, level int, in *playv1.SpellSlot) error {
	if level == 0 {
		return badCast("a cantrip is cast with no slot")
	}
	if !grant.AlsoWithSlot {
		return badCast("this grant does not cast the spell with a slot")
	}
	p.grant = nil // a slot spends no use
	return p.planSlotted(in)
}

// planRitual plans a ritual: it spends no slot and cannot be cast at a higher level.
func (p *castPlan) planRitual() error {
	if !p.osp.Ritual {
		return errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_NOT_A_RITUAL, "this spell does not have the ritual tag")
	}
	if !p.osp.CanRitual {
		return errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_CLASS_CANNOT_RITUAL, "the character cannot cast this spell as a ritual")
	}
	p.minutes = p.osp.RitualMinutes
	return nil
}

// planCantrip plans a cantrip: it is cast with no slot.
func (p *castPlan) planCantrip(in *playv1.SpellSlot) error {
	if in != nil {
		return badCast("a cantrip is cast with no slot")
	}
	p.minutes = p.osp.CastMinutes
	return nil
}

// planSlotted plans a spell cast with a slot: one of at least the spell's level that the caster has free.
func (p *castPlan) planSlotted(in *playv1.SpellSlot) error {
	if in == nil || in.GetLevel() < int32(p.osp.Spell.Level) || in.GetLevel() > 9 { //nolint:gosec // a spell level is 1 to 9
		return badCast("slot must be a spell slot of at least the spell's level")
	}
	i := slices.IndexFunc(p.osp.Slots, func(sl link.CastSlot) bool { return sl.Level == int(in.GetLevel()) && sl.Pact == in.GetPact() })
	if i < 0 {
		return badCast("slot is not one the caster has free")
	}
	p.slot = &slotRef{Level: in.GetLevel(), Pact: in.GetPact()}
	p.minutes = p.osp.CastMinutes
	return nil
}

// checkCastTargets checks how many targets the spell takes: a player is held to the number and the master's cast past it
// is noted (checkCount); a spell that reaches only the caster takes the caster by itself.
func (s *Service) checkCastTargets(_ context.Context, c *combatTx, m authz.Membership, plan castPlan) error {
	sp := plan.osp.Spell
	switch {
	case plan.osp.Effect == link.EffectSummon && !plan.osp.NPC:
		if len(plan.g.targets) > 0 {
			return badCast("a summoning spell takes no targets: the creatures appear next to the caster")
		}
	case sp.SelfOnly():
		if slices.ContainsFunc(plan.g.targets, func(t link.Character) bool { return t.ID != plan.g.caster.ID }) {
			return badCast("this spell reaches the caster alone: leave the targets out")
		}
	default:
		if !sp.Area && len(plan.g.targets) == 0 && (plan.osp.Effect != link.EffectNarrated || sp.Picked || sp.Willing) {
			return badCast("this spell needs a target")
		}
		limit := sp.MaxTargetsAt(levelOf(plan))
		refusal := badCast(fmt.Sprintf("this spell takes at most %d targets with this slot", limit))
		return checkCount(&c.warn, viewerOf(m), plan.g.caster.ID, len(plan.g.targets), limit, refusal)
	}
	return nil
}

// checkCastInput checks what a spell that takes effect needs from the request: the
// dice of a spell that rolls them (RN-18), the summoning choice of a summoning spell
// and no armor on a Mage Armor target.
func (s *Service) checkCastInput(ctx context.Context, c *combatTx, m authz.Membership, plan castPlan) error {
	if plan.mend != nil {
		return s.mustRollPool(ctx, c.tx, m, plan.in, plan.rolled)
	}
	switch plan.osp.Effect {
	case link.EffectHeal, link.EffectTempHP:
		if shaping.RollsDice(plan.osp) {
			if err := s.mustRollPool(ctx, c.tx, m, plan.in, plan.rolled); err != nil {
				return err
			}
		}
	case link.EffectArmorClass:
		if err := s.checkNoArmor(ctx, c, m, plan); err != nil {
			return err
		}
	}
	if plan.pick != nil != (plan.osp.Effect == link.EffectSummon && !plan.osp.NPC) {
		return badCast("summon is for a summoning spell, and a summoning spell needs it")
	}
	return nil
}

// checkNoArmor checks no Mage Armor target wears armor.
func (s *Service) checkNoArmor(ctx context.Context, c *combatTx, m authz.Membership, plan castPlan) error {
	for _, t := range s.effectTargets(plan) {
		mage, err := s.roster.MageArmorAC(ctx, c.tx, m.CampaignID, t.ID)
		if err != nil {
			return err
		}
		if mage.Applies && mage.Wears {
			return errCasting(playv1.CastingBlockedReason_CASTING_BLOCKED_REASON_TARGET_WEARS_ARMOR, "Mage Armor asks for a creature that wears no armor")
		}
	}
	return nil
}

// effectTargets are the characters the server applies the spell's effect to: the
// player characters among the targets (an NPC keeps no hit points or armor class
// outside a combat), and the caster for a spell that reaches only the caster.
func (s *Service) effectTargets(plan castPlan) []link.Character {
	targets := plan.g.targets
	if len(targets) == 0 && plan.osp.Spell.SelfOnly() {
		targets = []link.Character{plan.g.caster}
	}
	return slices.DeleteFunc(slices.Clone(targets), func(t link.Character) bool { return !t.Player })
}
