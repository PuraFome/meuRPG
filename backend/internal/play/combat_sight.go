package play

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/sight"
	"github.com/PuraFome/meuRPG/backend/internal/rules/combat"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
	"github.com/PuraFome/meuRPG/backend/internal/rules/vision"
)

// eyes is the one place that makes a sight.Look of two combatants, for a reaction window, an opportunity attack and the
// master's warning of one: the hides, the effects, the areas of the combat and its fog (nil without one).
type eyes struct {
	hiding  []playdb.CombatHiding
	states  map[string][]playdb.CombatantState
	zones   []*zone
	theatre bool
	board   grid.Grid
	fog     *fogSight
	all     []playdb.Combatant // the combatants as read with the eyes, for the mount of a rider
	// haze and shownHaze are what is in the way of sight on a map without fog (hazed): of every zone, and of the ones a player reads.
	haze, shownHaze sight.Haze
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
	e = eyes{theatre: isTheatre(enc), board: boardOf(enc), fog: fog}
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
	return e.hazed(), err
}

// knows is the half of perceives that is RN-10's and no sense of the observer: a player never learns of an NPC the master
// hides, or whose square the player does not see on the fog.
func (e eyes) knows(obs, subj playdb.Combatant) bool {
	if obs.Kind != kindPlayer || subj.Kind != kindNPC {
		return true
	}
	return !subj.Hidden && (e.fog == nil || obs.UserID == nil || e.fog.seesNPC(*obs.UserID, e.all, subj))
}

// inAir says the subject is in the air, as the combat keeps it: a pair is when its mount is, whatever its rider's own.
func (e eyes) inAir(subj playdb.Combatant) bool {
	if mount := ridingOn(e.all, subj); mount != nil {
		subj = *mount
	}
	return bodyOf(subj).InTheAir()
}

// perceives says whether the observer, with the senses of its sheet, sees the subject now: any square of the one sees any
// of the other, the observer from the squares that look out of its space, at the distance from such a square. No
// sense passes the master's hidden mark against a player, whose player must also see the token (RN-10).
func (e eyes) perceives(obs, subj playdb.Combatant, senses link.Senses) bool {
	if !e.knows(obs, subj) {
		return false
	}
	return e.look(obs, subj, senses).sees()
}

// view is a sight.Look with what the fog map lets those senses see: onMap for an observer that looks out of one square
// (nil without a fog map), from, to and see for one that looks out of several.
type view struct {
	sight.Look
	onMap func(vision.Senses) bool
	from  []grid.Square
	to    grid.Space
	see   func(grid.Space, vision.Senses) bool
}

func (v view) sees() bool {
	if v.from != nil {
		return v.SeesFromAny(v.from, v.to, v.see)
	}
	return v.Sees(v.onMap)
}

func (v view) withoutSight() bool {
	if v.from != nil {
		return v.WithoutSightFromAny(v.from, v.to, v.see)
	}
	return v.WithoutSight(v.onMap)
}

// look is one combatant looking at another.
func (e eyes) look(obs, subj playdb.Combatant, senses link.Senses) view {
	look := sight.Look{
		Senses:    senses,
		Blinded:   slices.Contains(obs.Conditions, "condition:blinded"),
		Deafened:  slices.Contains(obs.Conditions, conditionDeafened) || silencedBy(e.zones, e.board, e.all, obs),
		Invisible: slices.Contains(subj.Conditions, "condition:invisible"),
		Outlined:  hasEffect(e.states, subj.ID, "spell:faerie-fire"),
		Unnoticed: slices.ContainsFunc(e.hiding, func(h playdb.CombatHiding) bool { return h.HiderID == subj.ID && h.ObserverID == obs.ID && !h.Noticed }),
		Airborne:  e.inAir(subj),
	}
	out := view{}
	if placed(obs) && placed(subj) {
		from, to := spreadOf(e.all, obs, true), spreadOf(e.all, subj, obs.UserID == nil)
		dc, dr := grid.Gap(from, to)
		look.DistanceSqFt, look.Measured = vision.DistSqFt(grid.Square{}, grid.Square{Col: dc, Row: dr}), !e.theatre
		if e.fog == nil {
			if haze := e.haze; haze != nil {
				out.onMap = func(v vision.Senses) bool { return haze(from, to, v) }
			}
		} else {
			see := func(sq grid.Space, v vision.Senses) bool { return maplink.CanSeeSpace(e.fog.sight, sq, v, to) }
			if squares := maplink.Looking(e.fog.sight, from); squares != nil {
				out.from, out.to, out.see = squares, to, see
			} else {
				out.onMap = func(v vision.Senses) bool { return see(from, v) }
			}
		}
	}
	out.Look = look
	return out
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

// pair is what the attacker and the target perceive of each other. What the master's hidden mark gives a roll is
// worked out apart (unseenSides), so knows is not asked. A sense only adds to what a creature perceives, so the target's sheet is read only when it does
// not perceive the attacker without one.
func (e eyes) pair(attacker, target playdb.Combatant, senses link.Senses, targetSheet func() (link.Sheet, error)) (sight.Pair, error) {
	out, back := e.look(attacker, target, senses), e.look(target, attacker, link.Senses{})
	seen := sight.Pair{TargetPerceived: out.sees(), TargetOutOfSight: out.lost(), AttackerPerceived: back.sees(), AttackerNeedsNoSight: out.withoutSight()}
	seen.TargetOutOfShownSight = seen.TargetOutOfSight && e.lostToShown(attacker, target, senses)
	if seen.AttackerPerceived {
		return seen, nil
	}
	sheet, err := targetSheet()
	back.Senses = sheet.Senses
	seen.AttackerPerceived = err == nil && back.sees()
	seen.AttackerOutOfSight = err == nil && back.lost()
	seen.AttackerOutOfShownSight = seen.AttackerOutOfSight && e.lostToShown(target, attacker, back.Senses)
	return seen, err
}

// perceiving is the facts of one attack with what its two sides perceive of each other, and the attacker and the enemies
// beside it.
func (s *Service) perceiving(ctx context.Context, c *combatTx, f modeFacts, attacker, target playdb.Combatant, senses link.Senses) (modeFacts, error) {
	e, err := s.eyesOf(ctx, c)
	if err != nil {
		return f, err
	}
	pairs := s.pairsOf(ctx, c.tx, c.session.CampaignID, e, attacker, senses)
	f.seen = pairs.Of(target.ID, target)
	f.fright = e.fright(attacker, senses)
	f = f.withFoes(attacker, pairs)
	return f, pairs.Err
}

// pairsOf is what a combatant and each creature it is asked about perceive of each other, over what a read of the combat
// already has: once for each, and nothing for one nobody asks about. The caller checks Err after the last.
func (s *Service) pairsOf(ctx context.Context, tx pgx.Tx, campaignID string, e eyes, who playdb.Combatant, senses link.Senses) *sight.Book[playdb.Combatant, sight.Pair] {
	return sight.NewBook(func(c playdb.Combatant) (sight.Pair, error) {
		return e.pair(who, c, senses, func() (link.Sheet, error) { return s.bareSheetOf(ctx, tx, campaignID, c) })
	})
}

// A frightened creature has disadvantage only while a source of its fear is in sight, and walks no nearer to one it
// sees (SRD 5.1, Frightened).

const frightened = "condition:frightened"

// fright is what one creature sees of what it fears.
type fright struct {
	seen []playdb.Combatant // the sources in its line of sight
	lost bool               // there are sources and none is in sight
}

// fright is the one answer to "does this creature see what it fears". The sources are the casters of the effects that
// frighten it and the ones kept with its condition; with none kept, the fear is from no known source.
func (e eyes) fright(who playdb.Combatant, senses link.Senses) (out fright) {
	if !slices.Contains(who.Conditions, frightened) {
		return out
	}
	ids := e.fearSources(who)
	for _, id := range ids {
		src, ok := combatantByID(e.all, id)
		if !ok || src.Defeated || src.Dismissed {
			continue
		}
		if look := e.look(who, src, senses); !look.Blinded && look.sees() {
			out.seen = append(out.seen, src)
		}
	}
	out.lost = len(ids) > 0 && len(out.seen) == 0
	return out
}

func (e eyes) fearSources(who playdb.Combatant) (ids []string) {
	for _, src := range readConditionSources(who.ConditionSources) {
		if src.Condition == frightened && src.SourceID != "" && slices.Contains(manualConditions(who), frightened) {
			ids = append(ids, src.SourceID)
		}
	}
	for _, st := range effectsOn(e.states, who.ID) {
		if st.SourceID != nil && slices.Contains(st.ConditionKeys, frightened) {
			ids = append(ids, *st.SourceID)
		}
	}
	return ids
}

// fact is the fear as the rules read it, naming a source that whoever rolls sees (reads).
func (f fright) fact(reads func(playdb.Combatant) bool) combat.Fear {
	fear := combat.Fear{OutOfSight: f.lost}
	if i := slices.IndexFunc(f.seen, reads); i >= 0 {
		fear.Name = f.seen[i].Label
	} else if len(f.seen) > 0 {
		fear.Name, fear.Unread = f.seen[0].Label, true
	}
	return fear
}

// checkFear is the fear as it counts in an ability check of a combatant of the running combat.
func (s *Service) checkFear(ctx context.Context, tx pgx.Tx, q *playdb.Queries, campaignID string, enc playdb.Encounter, who playdb.Combatant, senses link.Senses) (combat.Fear, error) {
	if !slices.Contains(who.Conditions, frightened) {
		return combat.Fear{}, nil
	}
	fog, err := s.fogSightIn(ctx, tx, campaignID, enc)
	if err != nil {
		return combat.Fear{}, err
	}
	e, err := readEyes(ctx, q, enc, fog)
	// Who reads the name is the player who plays the combatant, a character or a creature of theirs (RN-10).
	v, errReader := s.playerViewerOf(ctx, tx, campaignID, who.CharacterID, enc, e.all, who)
	return e.fright(who, senses).fact(v.sees), cmp.Or(err, errReader)
}

// planUnlessFeared plans a player's walk or jump, and refuses one that ends nearer to a source of fear than it starts:
// the mover's fear, or its rider's who steers it, of a source that one sees and the player sees (RN-10).
func (s *Service) planUnlessFeared(ctx context.Context, a *moveAttempt) error {
	if !slices.Contains(a.target.Conditions, frightened) && !slices.Contains(a.actor.Conditions, frightened) {
		return s.planPlayerMove(ctx, a)
	}
	e, err := s.eyesOf(ctx, a.c)
	if err != nil {
		return err
	}
	asked := a.target
	if a.req.jump != playv1.JumpKind_JUMP_KIND_HIGH { // which moves nobody
		asked.GridCol, asked.GridRow = &a.col, &a.row
	}
	for _, who := range []playdb.Combatant{a.actor, a.target} {
		sheet, err := s.sheetOf(ctx, a.c.tx, a.req.m.CampaignID, who)
		if err != nil {
			return err
		}
		for _, src := range e.fright(who, sheet.Senses).seen {
			from, _ := distanceFt(a.cs, a.target, src) // the squares of what moves, for a rider too
			if to, ok := distanceFt(a.cs, asked, src); ok && to < from && a.v.sees(src) {
				return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_FRIGHTENED, "a frightened creature does not willingly move nearer to the source of its fear",
					func(b *playv1.EncounterBlocked) { b.CombatantIds = []string{src.ID, who.ID} })
			}
		}
	}
	return s.planPlayerMove(ctx, a)
}
