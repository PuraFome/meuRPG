package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// eyes is the one place that makes a sight.Look of two combatants, for a reaction window, an opportunity attack and the
// master's warning of one: the hides, the effects, the areas of the combat and its fog (nil without one).
type eyes struct {
	hiding  []playdb.CombatHiding
	states  map[string][]playdb.CombatantState
	zones   []*zone
	theatre bool
	fog     *fogSight
	all     []playdb.Combatant // the combatants as read with the eyes, for the mount of a rider
}

// eyesOf reads the eyes of a change, once for all the pairs it asks about.
func (s *Service) eyesOf(ctx context.Context, c *combatTx) (e eyes, err error) {
	if c.eyes != nil {
		return *c.eyes, nil
	}
	e, err = readEyes(ctx, c.q, c.enc, c.sight)
	c.eyes = &e // an error ends the change, so a half read one is never asked again
	return e, err
}

// readEyes reads the eyes of a combat with this fog.
func readEyes(ctx context.Context, q *playdb.Queries, enc playdb.Encounter, fog *fogSight) (e eyes, err error) {
	e = eyes{theatre: isTheatre(enc), fog: fog}
	if e.hiding, err = q.ListHiding(ctx, enc.ID); err != nil {
		return e, fmt.Errorf("list the hides: %w", err)
	}
	if e.all, err = q.ListCombatants(ctx, enc.ID); err != nil {
		return e, fmt.Errorf("list the combatants: %w", err)
	}
	states, err := q.ListCombatantStates(ctx, enc.ID)
	if e.states = statesOf(states); err == nil {
		e.zones, err = readZonesOf(ctx, q, enc.ID)
	}
	return e, err
}

// knows is the half of perceives that is RN-10's and no sense of the observer: a player never learns of an NPC the master
// hides, or whose square the player does not see on the fog.
func (e eyes) knows(obs, subj playdb.Combatant) bool {
	if obs.Kind != kindPlayer || subj.Kind != kindNPC {
		return true
	}
	return !subj.Hidden && (e.fog == nil || obs.UserID == nil || e.fog.seesNPC(*obs.UserID, subj))
}

// inAir says the subject is in the air, as the combat keeps it: a pair is when its mount is, whatever its rider's own.
func (e eyes) inAir(subj playdb.Combatant) bool {
	if mount := ridingOn(e.all, subj); mount != nil {
		subj = *mount
	}
	return bodyOf(subj).InTheAir()
}

// perceives says whether the observer, with the senses of its sheet, sees the subject now, each on the square it carries. No
// sense passes the master's hidden mark against a player, whose player must also see the token (RN-10).
func (e eyes) perceives(obs, subj playdb.Combatant, senses link.Senses) bool {
	if !e.knows(obs, subj) {
		return false
	}
	look, onMap := e.look(obs, subj, senses)
	return look.Sees(onMap)
}

// look is one combatant looking at another, and what the fog map lets those senses see (nil without one).
func (e eyes) look(obs, subj playdb.Combatant, senses link.Senses) (sight.Look, func(vision.Senses) bool) {
	look := sight.Look{
		Senses:    senses,
		Blinded:   slices.Contains(obs.Conditions, "condition:blinded"),
		Deafened:  slices.Contains(obs.Conditions, conditionDeafened) || silencedBy(e.zones, obs),
		Invisible: slices.Contains(subj.Conditions, "condition:invisible"),
		Outlined:  hasEffect(e.states, subj.ID, "spell:faerie-fire"),
		Unnoticed: slices.ContainsFunc(e.hiding, func(h playdb.CombatHiding) bool { return h.HiderID == subj.ID && h.ObserverID == obs.ID && !h.Noticed }),
		Airborne:  e.inAir(subj),
	}
	var onMap func(vision.Senses) bool
	if placed(obs) && placed(subj) {
		from, to := squareOfCombatant(obs), squareOfCombatant(subj)
		look.DistanceSqFt, look.Measured = vision.DistSqFt(from, to), !e.theatre
		if e.fog != nil {
			onMap = func(v vision.Senses) bool { return e.fog.sight.CanSee(from, v, to) }
		}
	}
	return look, onMap
}

// seesMover is perceives for the mover of an opportunity attack: a mount and its rider are seen when either is.
func (e eyes) seesMover(obs, mover playdb.Combatant, cs []playdb.Combatant, senses link.Senses) bool {
	e.all = append([]playdb.Combatant{mover}, e.all...) // a rider is where the move leaves its mount, in the air or not
	return e.perceives(obs, mover, senses) || slices.ContainsFunc(cs, func(c playdb.Combatant) bool {
		c.GridCol, c.GridRow = mover.GridCol, mover.GridRow // the pair stands on the mover's square
		return samePair(c, mover) && e.perceives(obs, c, senses)
	})
}

// sees says whether the reactor sees the actor now, with the senses of its sheet.
func (s *Service) sees(ctx context.Context, c *combatTx, r, actor playdb.Combatant) (bool, error) {
	e, err := s.eyesOf(ctx, c)
	if err != nil {
		return false, err
	}
	sheet, err := s.sheetOf(ctx, c.tx, c.session.CampaignID, r)
	return err == nil && e.perceives(r, actor, sheet.Senses), err
}

// attackPair is what the advantage rules read about the two of one attack besides the combat: who perceives whom, and
// of the target's sheet its features that give attacks against it disadvantage.
type attackPair struct {
	seen   sight.Pair
	target link.Traits
}

// pair is what the attacker and the target perceive of each other. The hidden mark of the master changes no roll, so
// knows is not asked.
func (e eyes) pair(attacker, target playdb.Combatant, senses link.Senses, targetSheet link.Sheet) attackPair {
	out, onMap := e.look(attacker, target, senses)
	back, backOnMap := e.look(target, attacker, targetSheet.Senses)
	return attackPair{
		seen:   sight.Pair{TargetPerceived: out.Sees(onMap), AttackerPerceived: back.Sees(backOnMap), AttackerNeedsNoSight: out.WithoutSight(onMap)},
		target: link.Traits{AttackedDisadvantage: targetSheet.Traits.AttackedDisadvantage},
	}
}

// perceiving is the facts of one attack with what its two sides perceive of each other.
func (s *Service) perceiving(ctx context.Context, c *combatTx, f modeFacts, attacker, target playdb.Combatant, senses link.Senses) (modeFacts, error) {
	e, err := s.eyesOf(ctx, c)
	if err != nil {
		return f, err
	}
	sheet, err := s.sheetOf(ctx, c.tx, c.session.CampaignID, target)
	f.pair = e.pair(attacker, target, senses, sheet)
	return f, err
}

// pairsOf is perceiving for the targets a combatant's attacks list, read outside a change: once for each, and nothing
// when no attack lists a target. The caller checks Err after the lists.
func (s *Service) pairsOf(ctx context.Context, campaignID string, d *encounterData, fog *fogSight, who playdb.Combatant, senses link.Senses) *sight.Book[playdb.Combatant, attackPair] {
	var e *eyes
	return sight.NewBook(func(c playdb.Combatant) (attackPair, error) {
		if e == nil {
			read, err := readEyes(ctx, s.queries, d.enc, fog)
			if err != nil {
				return attackPair{}, err
			}
			e = &read
		}
		sheet, err := s.sheetOf(ctx, nil, campaignID, c)
		if err != nil {
			return attackPair{}, err
		}
		return e.pair(who, c, senses, sheet), nil
	})
}
