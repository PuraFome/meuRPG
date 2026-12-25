package play

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
	"github.com/PuraFome/meuRPG/backend/internal/play/distance"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/rulewarn"
)

// How far the target is in a combat without a map (RN-25): the attacker says it, play/distance says
// what it is worth, and this file reads and keeps what play needs of it.

// far is the attack as its distance reads it.
func (s attackShape) far() distance.Attack {
	return distance.Attack{Melee: s.Melee, Thrown: s.Thrown, ReachFt: s.MeleeReachFt, RangeFt: s.RangeFt, LongFt: s.LongRangeFt}
}

// measured is the distance the attack is read at: the one taken without a map, else the squares'.
func (s attackShape) measured(dist int32, known bool) (int32, bool) {
	if s.farFt > 0 {
		return s.farFt, true
	}
	return dist, known
}

// shapeOfSpellAt is shapeOfSpell read at the distance taken.
func shapeOfSpellAt(sp link.Spell, aim distance.Aim) attackShape {
	shape := shapeOfSpell(sp)
	shape.farFt = aim.Ft
	return shape
}

// thrownFar is hitFacts.thrownAtRange by the distance taken.
func (h hitFacts) thrownFar() bool {
	shape := shapeOfAttack(h.attack)
	return !h.opportunity && shape.Thrown && shape.rangedAt(h.farFt, true)
}

// replaying says the request run is one the server kept: a die's answer or a reaction window's replay.
func (c *combatTx) replaying(ctx context.Context) bool {
	_, answering := heldReplyOf(ctx)
	return answering || c.replay != nil
}

// distanceAim takes the distance of an attack on a target (distance.Attack.Take), and words its refusal.
func distanceAim(theatre, master, replay bool, stored beside.State, shape attackShape, said playv1.AttackDistance, attacker, target playdb.Combatant) (distance.Aim, error) {
	aim, err := shape.far().Take(distance.Ask{Said: said, Master: master, Beside: stored.Has(attacker.ID, target.ID), OnMap: !theatre, Self: attacker.ID == target.ID, Replay: replay})
	switch {
	case errors.Is(err, distance.ErrNotBeside):
		return aim, connect.NewError(connect.CodePermissionDenied, err)
	case err != nil:
		return aim, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return aim, nil
}

// errBeyondReach is what a player gets for a target beyond the attack's reach without a map: no feet are
// missing, as none were measured.
func errBeyondReach() error {
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_TARGET_OUT_OF_REACH, "the target is beyond the attack's range")
}

// askedFromOtherDistance says the request a roll uses was asked from another distance than the roll's.
func askedFromOtherDistance(ctx context.Context, c *combatTx, requestID string) (bool, error) {
	if c.far.Key() == "" {
		return false, nil
	}
	other, err := c.q.RollModeAskedFromOtherDistance(ctx, playdb.RollModeAskedFromOtherDistanceParams{EncounterID: &c.enc.ID, RequestID: requestID, Distance: c.far.Key()})
	if err != nil {
		return false, fmt.Errorf("read the distance of the roll mode request: %w", err)
	}
	return other, nil
}

// takeAim takes the distance of the attack, without a map. An attack of a turn (the familiar's given up one too) and a
// readied one may say it: an opportunity attack, a reaction by hand and a throw back ask nothing.
func (f *attackFlow) takeAim(ctx context.Context) error {
	said := f.req.GetDistance()
	if distance.Sent(said) != playv1.AttackDistance_ATTACK_DISTANCE_UNSPECIFIED && f.call.asReaction && !f.call.forfeit && f.readied == nil {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("an attack as a reaction takes no distance"))
	}
	stored, err := f.c.besideNow(ctx)
	if err != nil {
		return err
	}
	f.aim, err = distanceAim(isTheatre(f.c.enc), f.v.mayGoPast(), f.c.replaying(ctx), stored, f.modeShape(), said, f.attacker, f.target)
	f.c.far = f.aim
	return err
}

// takeAims takes the distance of each target of a spell that rolls to hit, without a map; a spell with no
// attack roll takes none (its mark is beyond_reach).
func (f *castFlow) takeAims(ctx context.Context) error {
	stored, err := f.c.besideNow(ctx)
	if err != nil {
		return err
	}
	f.out.modes.aims = map[string]distance.Aim{}
	for i, t := range f.targets {
		if f.sp.AttackType == "" {
			if t.said != playv1.AttackDistance_ATTACK_DISTANCE_UNSPECIFIED {
				return connect.NewError(connect.CodeInvalidArgument, errors.New("this spell makes no attack roll: leave distance out"))
			}
			continue
		}
		target := f.targs[i]
		aim, err := distanceAim(isTheatre(f.c.enc), f.v.mayGoPast(), f.c.replaying(ctx), stored, shapeOfSpell(f.sp), t.said, f.caster, target)
		if err != nil {
			return err
		}
		f.out.modes.aims[target.ID] = aim
		if !aim.Beyond() || f.v.answersForPlayer() {
			continue
		}
		// Beyond it, a player is refused and the master warned (RN-18).
		if err := f.c.warn.Take(f.v.mayGoPast(), rulewarn.Break{Rule: playv1.MasterRule_MASTER_RULE_SPELL_RANGE, Breaker: f.caster.ID, Target: target.ID}, errBeyondReach()); err != nil {
			return err
		}
	}
	return nil
}

// pinnedRequest is the request a cast that waits keeps: as sent, with the distance taken for each target
// (distance.Keep), and for a twinned one that of its second target.
func (f *castFlow) pinnedRequest() *playv1.CastSpellRequest {
	pinned, _ := proto.Clone(f.req).(*playv1.CastSpellRequest)
	var twin distance.Aim
	if n := len(pinned.GetTargets()); n < len(f.targets) {
		twin = f.out.modes.aims[f.targets[n].id]
	}
	for i, t := range pinned.GetTargets() {
		if i < len(f.targets) {
			t.Distance = distance.Keep(t.GetDistance(), f.out.modes.aims[f.targets[i].id], twin)
		}
	}
	return pinned
}
