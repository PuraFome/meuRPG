package reach

import (
	"math"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	rulesv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/rules/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/rules"
)

// DistantSpells are the keys of the spells the caster can make Distant now: the spell takes the option (its range doubles) and
// the points left pay for it, the two checks a cast makes (rules.Content.MetamagicOptions and the sorcery points).
func DistantSpells(spells []*rulesv1.SpellOption, points int32) map[string]bool {
	out := map[string]bool{}
	for _, sp := range spells {
		for _, o := range sp.GetMetamagicOptions() {
			if o.GetKey() == rules.MetamagicDistant && o.GetAllowed() && rules.CanSpend(int(points), int(o.GetCost())) {
				out[sp.GetSpell().GetKey()] = true
			}
		}
	}
	return out
}

// Doubled is how far a spell reaches when its caster makes it Distant: the range in feet (rules.DistantRangeFt), whether it
// has one, the slack of the list, and whether the caster can make it Distant at all.
type Doubled struct {
	Limit   int32
	Limited bool
	Slack   int32
	Can     bool
}

// MarkTooFarDistant sets TooFarDistant of the listed targets: beyond the doubled range, the way TooFar is beyond the range.
// It equals TooFar where the caster cannot make the spell Distant and where the distance is unknown.
func MarkTooFarDistant(targets []*playv1.TargetInReach, casterID string, d Doubled) {
	for _, t := range targets {
		t.TooFarDistant = t.GetTooFar()
		if d.Can && t.DistanceFt != nil {
			t.TooFarDistant = d.Limited && t.GetCombatantId() != casterID && Beyond(t.GetDistanceFt(), d.Limit, d.Slack)
		}
	}
}

// Of is how far a player's spell reaches from the caster in feet, and whether it has a limit at all: Self reaches the caster
// alone (an area that comes out of the caster has no limit), or reachFt when the spell picks a creature; Touch 5 ft; a ranged
// spell its range; sight, unlimited and special ranges are left to the table.
func Of(kind string, rangeFt, reachFt int, area bool) (int32, bool) {
	switch kind {
	case rules.RangeSelf:
		if reachFt > 0 {
			return conv.Int32(min(reachFt, math.MaxInt32)), true
		}
		return 0, !area
	case rules.RangeTouch:
		return TouchFt, true
	case rules.RangeRanged:
		return conv.Int32(min(max(rangeFt, 0), math.MaxInt32)), true
	}
	return 0, false
}

// AttackMelee is the melee reach of an attack: 5 ft, or the longer reach its line has.
// A weapon rule, a pseudo-weapon or a stat block gives it in ReachFt; a melee weapon with the
// reach property (a glaive, a halberd, a whip) has it as its range, with no long range.
// A creature's stat block gives it in ReachFt too, but an NPC's basic sheet has it in RangeFt.
func AttackMelee(a link.Attack) int {
	ft := max(TouchFt, a.ReachFt)
	if a.Melee && a.LongRangeFt == 0 {
		ft = max(ft, a.RangeFt)
	}
	return ft
}

// Attack is how far the attack reaches for a player: its range, or for an opportunity attack
// the melee reach, whatever range the weapon has when thrown.
func Attack(a link.Attack, asReaction bool) int32 {
	if asReaction {
		return conv.Int32(min(AttackMelee(a), math.MaxInt32))
	}
	return conv.Int32(min(max(a.RangeFt, a.LongRangeFt, a.ReachFt, TouchFt), math.MaxInt32))
}

// Opportunity says an attack can be an opportunity attack: a melee weapon, rolled against the armor class.
func Opportunity(a link.Attack) bool { return a.Melee && !a.Save && a.CastSpellKey == "" }

// Melee is how far a creature's melee attacks reach: the largest of their reaches, 0 with none that can be an opportunity attack.
// An attack with a long range is a thrown weapon, whose range is not a reach (AttackMelee).
func Melee(attacks []link.Attack) int {
	ft := 0
	for _, a := range attacks {
		if Opportunity(a) {
			ft = max(ft, AttackMelee(a))
		}
	}
	return ft
}
