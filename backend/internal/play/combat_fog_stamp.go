package play

import (
	"context"
	"fmt"
	"slices"

	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seconddmg"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// fogSeen is the record of who saw an NPC a line names (a hit of a spell, a target of an effect, a save or a heal of
// Channel Divinity) when the line was written on a map with the fog of war: Fogged says the NPC was in the fog, and
// SeenMask, bits of the event's CoverUsers, says to which players it was in sight. combatTx.markSeen sets the bits;
// combatTx.markNPC (the entries of a Channel Divinity action and the targets of an effect) and the stamp of a placed cast
// (its hits) set Fogged. unseenBy reads it.
type fogSeen struct {
	Fogged   bool   `json:"fogged,omitempty"`
	SeenMask uint64 `json:"seen_mask,omitempty"`
}

// unseenBy says the target was an NPC in the fog that this player did not see when the line was written.
func (s fogSeen) unseenBy(users []string, userID string) bool {
	if !s.Fogged {
		return false
	}
	j := slices.Index(users, userID)
	return j < 0 || s.SeenMask&(1<<j) == 0
}

// ---- the log: who could see it when it happened ----

// stamp writes into an event who could see its NPCs when it happened: Fogged, and
// SeenBy, the players (user IDs, never a name) who saw every NPC in it, at the
// square it stood on, or, for a move, on either square of it. A line with no NPC
// in it is left as it is. It is read from the sight taken before the change, which
// is how the table looked when it happened; it is never worked out again from a
// view that has changed. A Secret event (a hidden combatant is in it) is seen by no
// player: their revision does not count it and their stream does not hear it.
// Without fog, a Channel Divinity action gets the mark that it was made without fog (UnderFog false).
func (c *combatTx) stamp(ctx context.Context, kind string, ev actionEvent) (actionEvent, error) {
	if c.sight == nil {
		if kind == eventActionTaken && ev.Channel != nil { // no fog: the action says so, as no entry has a record
			ch := *ev.Channel
			ch.UnderFog = new(false)
			ev.Channel = &ch
		}
		return ev, nil
	}
	cs, err := c.q.ListCombatantsWithDismissed(ctx, c.enc.ID)
	if err != nil {
		return ev, fmt.Errorf("list the combatants: %w", err)
	}
	ground, err := c.svc.groundFor(ctx, c, cs...)
	if err != nil {
		return ev, err
	}
	ev.Second = c.stampSecond(ground, kind, ev.Second, cs) // who saw the second creature is kept apart from who saw the target
	if kind == eventDoorOpened {
		return c.stampDoor(ctx, ev, cs)
	}
	npcSquares := npcSquaresOf(ground, kind, ev, cs)
	if ev.Trap != nil { // the firing is public; what it did to an NPC is for the players who saw it
		ev.Trap = c.stampTrap(ev.Trap, cs)
	}
	if ev.Secret {
		ev.Fogged, ev.SeenBy = true, nil
		return ev, nil
	}
	if kind == eventActionTaken && ev.Channel != nil {
		ev = c.stampChannel(ev, cs) // the line itself is stamped below, as any line is
	}
	if kind == eventSpellCast && ev.Placed {
		return c.stampPlacedCast(ev, cs), nil
	}
	if line, ok := c.stampNamed(kind, ev, cs); ok {
		return line, nil
	}
	if len(npcSquares) == 0 {
		return ev, nil
	}
	ev.Fogged = true
	ev.SeenBy = c.seenByAll(npcSquares)
	return ev, nil
}

// stampList stamps an event kept as a plain map (RN-10): by the square of the one it is about, hidden or not, or else by the ids it names, by the rule of an effect's line.
func (c *combatTx) stampList(ctx context.Context, payload map[string]any, about string, ids ...string) (map[string]any, error) {
	ev, err := c.stamp(ctx, eventLastingAdded, actionEvent{Actor: about, Lasting: &lastingEvent{Targets: ids}})
	if ev.Fogged {
		payload["fogged"], payload["seen_by"] = true, ev.SeenBy
	}
	return payload, err
}

// stampSecond is the second creature of a damage with who saw it, a copy; nil for none.
func (c *combatTx) stampSecond(ground grid.Terrain, kind string, second *seconddmg.Roll, cs []playdb.Combatant) *seconddmg.Roll {
	if second == nil {
		return nil
	}
	two := *second
	if sq := npcSquaresOf(ground, kind, actionEvent{Target: two.Target}, cs); len(sq) > 0 {
		two.Fogged, two.SeenBy = true, c.seenByAll(sq)
	}
	return &two
}

// stampChannel is stamp for the entries of a Channel Divinity action: each NPC a save or a heal names keeps who saw it
// (fogSeen, a mask over the event's CoverUsers), nobody for one the master had hidden or that stands on no square. The
// event keeps its own copy of the channel event.
func (c *combatTx) stampChannel(ev actionEvent, cs []playdb.Combatant) actionEvent {
	ch := *ev.Channel
	ch.Heals, ch.Turns = slices.Clone(ch.Heals), slices.Clone(ch.Turns)
	mark := func(id string, hidden bool, s *fogSeen) {
		j := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == id })
		if j < 0 || cs[j].Kind != kindNPC {
			return
		}
		c.markNPC(&ev, s, cs, cs[j], hidden, nil)
	}
	for i := range ch.Heals {
		mark(ch.Heals[i].Target, ch.Heals[i].HiddenAtAction, &ch.Heals[i].fogSeen)
	}
	for i := range ch.Turns {
		mark(ch.Turns[i].Target, ch.Turns[i].HiddenAtAction, &ch.Turns[i].fogSeen)
	}
	ev.Channel = &ch
	return ev
}

// stampLine is stamp for the event being written: the line of an event is stamped with who could see it, except one that takes
// back an earlier action, which keeps the audience of the line it takes back (an undo, and the take-out of a group part, which
// takes the damage back as an undo does), so the two follow one rule. The end of a turn is not stamped: every player reads the
// turn pass, so it counts in everybody's revision, and its undo, which copies its audience, does too. A Secret end stays out of
// the players' log.
func (c *combatTx) stampLine(ctx context.Context, kind string, ev actionEvent) (actionEvent, error) {
	if kind == eventActionUndone || kind == eventTurnEnded || (kind == eventDamagePartRemoved && ev.AwaitsSum != "") {
		return ev, nil
	}
	return c.stamp(ctx, kind, ev)
}

// keepAudience keeps the event for who hears of the change's lines. The end of a turn is no line of the log: it widens the audience
// of no line written beside it.
func (c *combatTx) keepAudience(kind string, ev actionEvent) {
	if kind != eventTurnEnded {
		c.lines = append(c.lines, ev)
	}
}

// npcSquaresOf lists, for each NPC in the event, the squares where it could have
// been seen.
func npcSquaresOf(ground grid.Terrain, kind string, ev actionEvent, cs []playdb.Combatant) [][]grid.Square {
	var npcSquares [][]grid.Square
	for _, id := range ev.combatantIDs() {
		i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == id })
		if i < 0 || cs[i].Kind != kindNPC {
			continue
		}
		npcSquares = append(npcSquares, npcSightSquares(ground, kind, ev, cs, cs[i]))
	}
	return npcSquares
}

// npcSightSquares is where an NPC of an event could have been seen: its space
// where it stands and, for a move, where it left; an opportunity attack is judged
// on the square the mover left.
func npcSightSquares(ground grid.Terrain, kind string, ev actionEvent, cs []playdb.Combatant, npc playdb.Combatant) []grid.Square {
	var squares []grid.Square
	if placed(npc) {
		squares = append(squares, squareOfCombatant(npc))
	}
	if (kind == eventCombatantMoved || kind == eventCombatantMounted || kind == eventCombatantDismounted) && npc.ID == ev.Actor && ev.From != nil && ev.From.Placed {
		squares = append(squares, grid.Square{Col: int(ev.From.Col), Row: int(ev.From.Row)})
	}
	if kind == eventAttackRolled && ev.OfferID != "" && npc.ID == ev.Target {
		// An opportunity attack is made at the mover on the square it left: the line
		// is judged there, whatever the mover's square is now.
		squares = []grid.Square{{Col: int(ev.Col), Row: int(ev.Row)}}
	}
	return space.SquaresAt(ground, spreadOf(cs, npc, false), squares...)
}

// stampTrap fogs, in a copy of the firing, each NPC it caught with the players
// who saw it.
func (c *combatTx) stampTrap(trap *trapFireEvent, cs []playdb.Combatant) *trapFireEvent {
	t := *trap
	t.Caught = slices.Clone(t.Caught)
	for i, cc := range t.Caught {
		j := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == cc.Target })
		if j < 0 || cs[j].Kind != kindNPC {
			continue
		}
		t.Caught[i].Fogged, t.Caught[i].SeenBy = true, nil
		for _, u := range c.sight.sight.Users() {
			if c.sight.seesNPC(u, cs, cs[j]) {
				t.Caught[i].SeenBy = append(t.Caught[i].SeenBy, u)
			}
		}
	}
	return &t
}

// seenByAll lists the players who saw every NPC, each on one of its squares.
func (c *combatTx) seenByAll(npcSquares [][]grid.Square) []string {
	var seenBy []string
	for _, u := range c.sight.sight.Users() {
		all := true
		for _, squares := range npcSquares {
			if !c.sight.seesAny(u, squares) {
				all = false
				break
			}
		}
		if all {
			seenBy = append(seenBy, u)
		}
	}
	return seenBy
}

// stampPlacedCast is stamp for an area spell the server placed. Its line is the caster's
// player's always, with the targets they cannot see left out of it (RN-10): each NPC target
// keeps who saw it when it was hit (Fogged, SeenMask), and any other player has the line only
// if they saw at least one of the NPCs it hit, listing the ones they saw. A cast that hit no
// NPC is every player's, as any line with no NPC in it.
func (c *combatTx) stampPlacedCast(ev actionEvent, cs []playdb.Combatant) actionEvent {
	anySeen := false
	var seenSome []string
	for i := range ev.Hits {
		h := &ev.Hits[i]
		j := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == h.Target })
		if h.HiddenAtCast || j < 0 || cs[j].Kind != kindNPC || !placed(cs[j]) {
			continue
		}
		anySeen, h.fogSeen = true, fogSeen{Fogged: true}
		seenSome = c.markSeen(&ev, &h.fogSeen, cs, cs[j], seenSome)
	}
	if !anySeen {
		return ev
	}
	ev.Fogged, ev.SeenBy = true, seenSome
	if i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == ev.Actor }); i >= 0 && cs[i].UserID != nil && !slices.Contains(ev.SeenBy, *cs[i].UserID) {
		ev.SeenBy = append(ev.SeenBy, *cs[i].UserID) // the caster's player always has the line of their own spell
	}
	return ev
}

// markSeen records, for an NPC a line names (a hit of a spell, a target of an effect, a save or a heal of Channel
// Divinity), each player who sees it: as a bit of the target's mask (of the event's CoverUsers) and in the list of the
// players who saw some target. It returns that list.
func (c *combatTx) markSeen(ev *actionEvent, s *fogSeen, cs []playdb.Combatant, npc playdb.Combatant, seenSome []string) []string {
	for _, u := range c.sight.sight.Users() {
		if !c.sight.seesNPC(u, cs, npc) {
			continue
		}
		k := slices.Index(ev.CoverUsers, u)
		if k < 0 && len(ev.CoverUsers) < maxCoverUsers {
			ev.CoverUsers = append(ev.CoverUsers, u)
			k = len(ev.CoverUsers) - 1
		}
		if k >= 0 {
			s.SeenMask |= 1 << k
		}
		if !slices.Contains(seenSome, u) {
			seenSome = append(seenSome, u)
		}
	}
	return seenSome
}

// markNPC is the record of an NPC a save, a heal or an effect target names, made on a fog map: it is fogged, and each player
// who sees it is marked (markSeen) unless the master had it hidden or it stands on no square, and then no one saw it. It returns
// the list of players who saw some target, with this NPC's.
func (c *combatTx) markNPC(ev *actionEvent, s *fogSeen, cs []playdb.Combatant, npc playdb.Combatant, hidden bool, seenSome []string) []string {
	*s = fogSeen{Fogged: true}
	if placed(npc) && !hidden {
		return c.markSeen(ev, s, cs, npc, seenSome)
	}
	return seenSome
}

// stampNamed is stamp for a line that names a list of creatures, each player reading the ones they saw: the line of an effect
// and a Feather Fall's. It says false for any other.
func (c *combatTx) stampNamed(kind string, ev actionEvent, cs []playdb.Combatant) (actionEvent, bool) {
	switch {
	case lastingLineNamesTargets(kind, ev):
		return c.stampEffectLine(kind, ev, cs), true
	case ev.Reaction != nil && len(ev.Reaction.Saved2) > 0:
		return c.stampFeatherFall(kind, ev, cs), true
	}
	return ev, false
}

// lastingLineNamesTargets says the event is the line of an effect (added, changed or ended), which names
// the creatures it is on in Lasting.Targets.
func lastingLineNamesTargets(kind string, ev actionEvent) bool {
	return (kind == eventLastingAdded || kind == eventLastingChanged || kind == eventLastingEnded) && ev.Lasting != nil && len(ev.Lasting.Targets) > 0
}

// stampEffectLine is stamp for the line of an effect (RN-10): its targets alone say who gets it (Lasting.Seen keeps who saw each
// NPC), and Lasting.CasterSeen keeps who saw an NPC caster, which says who reads its name.
func (c *combatTx) stampEffectLine(kind string, ev actionEvent, cs []playdb.Combatant) actionEvent {
	l := *ev.Lasting
	ev, l.Seen = c.stampTargets(kind, ev, "", l.Targets, cs)
	l.CasterSeen, _, _ = c.markTargets(&ev, []string{ev.Actor}, cs)
	ev.Lasting = &l
	return ev
}

// stampFeatherFall is stamp for the line of a Feather Fall, by the creatures it saved as stampEffectLine is by the targets
// (Reaction.SavedSeen). The caster's player always has the line of their own spell.
func (c *combatTx) stampFeatherFall(kind string, ev actionEvent, cs []playdb.Combatant) actionEvent {
	re := *ev.Reaction
	ev, re.SavedSeen = c.stampTargets(kind, ev, ev.Actor, re.Saved2, cs)
	ev.Reaction = &re
	if i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == ev.Actor }); ev.Fogged && i >= 0 && cs[i].UserID != nil && !slices.Contains(ev.SeenBy, *cs[i].UserID) {
		ev.SeenBy = append(ev.SeenBy, *cs[i].UserID)
	}
	return ev
}

// stampTargets stamps a line that names the targets, and returns the record of each NPC among them.
func (c *combatTx) stampTargets(kind string, ev actionEvent, actor string, targets []string, cs []playdb.Combatant) (actionEvent, []effectSeen) {
	seen, seenSome, anyChar := c.markTargets(&ev, targets, cs)
	actorSquares := npcSquaresOf(c.readGround(), kind, actionEvent{Actor: actor}, cs)
	if len(seen) == 0 && len(actorSquares) == 0 {
		return ev, nil
	}
	ev.Fogged = true
	byActor := c.seenByAll(actorSquares)
	if len(seen) == 0 {
		ev.SeenBy = byActor
		return ev, nil
	}
	audience := seenSome
	if anyChar {
		audience = c.sight.sight.Users()
	}
	ev.SeenBy = slices.DeleteFunc(slices.Clone(audience), func(u string) bool {
		return len(actorSquares) > 0 && !slices.Contains(byActor, u)
	})
	return ev, seen
}

// markTargets makes the record of each NPC target (and writes into ev.CoverUsers the users its masks count). It returns
// the records, the players who saw some NPC target, and whether the targets hold a character.
func (c *combatTx) markTargets(ev *actionEvent, targets []string, cs []playdb.Combatant) (seen []effectSeen, seenSome []string, anyChar bool) {
	for _, id := range targets {
		j := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == id })
		if j < 0 {
			continue
		}
		if cs[j].Kind != kindNPC {
			anyChar = true
			continue
		}
		h := effectSeen{Target: id}
		seenSome = c.markNPC(ev, &h.fogSeen, cs, cs[j], cs[j].Hidden, seenSome)
		seen = append(seen, h)
	}
	return seen, seenSome, anyChar
}

// stampDoor writes into a door_opened event who may have the line, on a fog map,
// whoever opened the door (a player's character or an NPC): the players whose
// character saw or remembered the door's square when it happened, from the sight
// taken before the change (the door was still a wall to the light then, which the
// terrain the player knows has as a door), and the mover's own player. Nobody else
// gets the line: it would tell where a door is and that someone walked through it
// (RN-10). Never worked out again later.
func (c *combatTx) stampDoor(ctx context.Context, ev actionEvent, cs []playdb.Combatant) (actionEvent, error) {
	door := grid.Square{Col: int(ev.Col), Row: int(ev.Row)}
	ev.Fogged, ev.SeenBy = true, nil
	mover := doorMoverOf(c.readGround(), ev, cs)
	for _, u := range c.sight.sight.Users() {
		if u == mover.own {
			ev.SeenBy = append(ev.SeenBy, u)
			continue
		}
		if mover.npc && !c.sight.seesAny(u, mover.squares) {
			continue
		}
		known, err := c.sight.knownTerrain(ctx, c.tx, combatViewer{userID: u})
		if err != nil {
			return ev, err
		}
		if known != nil && known.Doors.At(door) != grid.DoorNone {
			ev.SeenBy = append(ev.SeenBy, u)
		}
	}
	return ev, nil
}

// doorMover is who opened a door: the player behind it (own, empty for none) and,
// for an NPC, the squares a player must have seen it on.
type doorMover struct {
	own     string
	npc     bool
	squares []grid.Square
}

// doorMoverOf finds who opened the door. An NPC that did is named in the line, so
// a player who only knows the door must also have seen the NPC, on the square it
// came from or the one it stands on, like any other line with an NPC in it.
func doorMoverOf(ground grid.Terrain, ev actionEvent, cs []playdb.Combatant) doorMover {
	var m doorMover
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.ID == ev.Actor })
	if i < 0 {
		return m
	}
	if cs[i].UserID != nil {
		m.own = *cs[i].UserID
	}
	if cs[i].Kind != kindNPC {
		return m
	}
	m.npc = true
	if placed(cs[i]) {
		m.squares = append(m.squares, squareOfCombatant(cs[i]))
	}
	if ev.From != nil && ev.From.Placed {
		m.squares = append(m.squares, grid.Square{Col: int(ev.From.Col), Row: int(ev.From.Row)})
	}
	m.squares = space.SquaresAt(ground, spreadOf(cs, cs[i], false), m.squares...)
	return m
}

// combatantIDs lists the combatants an event is about: who did it, who it was done
// to, the creature a Help is aimed at, every target of a spell or of a damage that settled several, and every creature a Feather Fall saved.
func (ev actionEvent) combatantIDs() []string {
	var ids []string
	add := func(id string) {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	add(ev.Actor)
	add(ev.Target)
	add(ev.Aimed)
	for _, h := range ev.Hits {
		if !h.HiddenAtCast { // the players' line never lists it: who sees it is no question of the line
			add(h.Target)
		}
	}
	for _, h := range ev.Settled {
		if !ev.Second.Is(h.Pending) { // a reader who does not see the second creature reads the line without it
			add(h.Target)
		}
	}
	if re := ev.Reaction; re != nil {
		for _, id := range re.Saved2 {
			if !slices.Contains(re.SavedHidden, id) {
				add(id)
			}
		}
	}
	return ids
}

// seenByViewer says whether the viewer may have the event's line as far as the fog
// goes: an event written before the fog was on, or with no NPC in it, is not
// stamped and follows the old rules; a stamped one only goes to those who saw it.
func (ev actionEvent) seenByViewer(v combatViewer) bool {
	return v.master || !ev.Fogged || slices.Contains(ev.SeenBy, v.userID)
}
