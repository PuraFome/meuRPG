package play

import (
	"context"
	"slices"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/contestrule"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Falling (SRD 5.1, Unconscious and "Dropping to 0 Hit Points"): who falls unconscious, or drops to 0 hit points as a
// player's character, falls prone, and stays so until it stands up. Prone is a condition of its own: no effect owns it.

// withFall adds Prone to list when the list is what makes the combatant unconscious.
func withFall(before, list []string) []string {
	if !slices.Contains(list, unconscious) || slices.Contains(before, unconscious) || len(list) >= maxConditions {
		return list
	}
	return appendOnce(slices.Clone(list), contestrule.CondProne)
}

// fallFor is withFall for a combatant that may be immune to Prone; fell says it added Prone.
func (c *combatTx) fallFor(ctx context.Context, who playdb.Combatant, list []string) (out []string, fell bool, err error) {
	out = withFall(who.Conditions, list)
	if len(out) == len(list) {
		return list, false, nil
	}
	immune, err := c.immuneToCondition(ctx, who, contestrule.CondProne)
	if immune || err != nil {
		return list, false, err
	}
	return out, true, nil
}

// fallProne puts Prone on a player's character that is at 0 hit points, and keeps the fall for the undo.
func (s *Service) fallProne(ctx context.Context, c *combatTx, who *playdb.Combatant) error {
	now, err := asNow(ctx, c, *who)
	if err != nil || now.Kind != kindPlayer {
		return err
	}
	if isProne(now) { // the fall is a second source of a Prone an effect gives
		return writeConditions(ctx, c, &now, now.Conditions, []string{contestrule.CondProne}, nil)
	}
	if len(now.Conditions) >= maxConditions {
		return nil
	}
	immune, err := c.immuneToCondition(ctx, now, contestrule.CondProne)
	if immune || err != nil {
		return err
	}
	*who = now
	if err := s.putConditions(ctx, c, who, contestrule.WithCondition(now.Conditions, contestrule.CondProne), nil); err != nil {
		return err
	}
	c.fell = append(c.fell, who.ID)
	return s.riderProne(ctx, c, who.ID)
}

// fallOnDrop is fallProne for the combatant of a character whose own hit points went from above 0 to 0. An undo that
// takes hit points away drops nobody: she was prone then, or stood up in a later action.
func (s *Service) fallOnDrop(ctx context.Context, c *combatTx, characterID string, before, after *playv1.CharacterVitals) error {
	if before.GetHitPointsCurrent() <= 0 || after.GetHitPointsCurrent() > 0 || c.enc.ID == "" || c.kind == eventActionUndone {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(cs, func(o playdb.Combatant) bool { return o.Kind == kindPlayer && o.CharacterID == characterID })
	if i < 0 {
		return nil
	}
	if isTheatre(c.enc) { // without a map every pair of theirs goes, prone already or not (sayDropped)
		c.dropped = append(c.dropped, cs[i].ID)
	}
	return s.fallProne(ctx, c, &cs[i])
}

// joinFalls gives each line the events of it that made somebody fall. An event that is a line of its own counts there alone.
func (b *logBuilder) joinFalls(lines []*logEntry) {
	own := map[string]bool{}
	for _, e := range lines {
		own[e.id] = true
	}
	for _, e := range lines {
		for _, id := range e.hosts {
			if f := b.falls[id]; f != nil && (id == e.id || !own[id]) {
				e.falls = append(e.falls, f)
			}
		}
	}
}

// fellRead are the labels of the creatures of the line's falls that the viewer reads: the master all of them; a player those
// whose conditions they read, never one the line kept from them (keptFrom). e is the line before forViewer narrows it.
func (e *logEntry) fellRead(v combatViewer, byID map[string]playdb.Combatant) (out []string) {
	for _, ev := range e.falls {
		if !ev.heardBy(v) {
			continue
		}
		for _, id := range ev.Fell {
			cb, ok := byID[id]
			if ok && (v.owns(cb) || v.gets(cb.Hidden || e.keptFrom(v, ev, cb, byID))) {
				out = append(out, cb.Label)
			}
		}
	}
	return out
}

// keptFrom says the line kept the creature from the viewer: one its hits, its firing or its effect's targets hold that the
// viewer does not read. One that none of them holds, nor the line's actor or target, is on a fog map kept unless fall, the
// event that made it fall, says the viewer saw it.
func (e *logEntry) keptFrom(v combatViewer, fall *actionEvent, cb playdb.Combatant, byID map[string]playdb.Combatant) bool {
	listed, unseen := e.struck(v, cb)
	if l := e.ev.Lasting; !unseen && l != nil && slices.Contains(l.Targets, cb.ID) {
		return !slices.Contains(readableTargets(e.ev, v, byID), cb.ID)
	}
	if listed || cb.ID == e.ev.Actor || cb.ID == e.ev.Target || v.sight == nil || cb.Kind != kindNPC {
		return unseen
	}
	return !fall.Fogged || !slices.Contains(fall.combatantIDs(), cb.ID) || !slices.Contains(fall.SeenBy, v.userID)
}

// struck says the line's firing or hits hold the creature, and whether one of them kept it from the viewer.
func (e *logEntry) struck(v combatViewer, cb playdb.Combatant) (listed, unseen bool) {
	if t := e.ev.Trap; t != nil {
		for _, cc := range t.Caught {
			if cc.Target == cb.ID {
				listed, unseen = true, unseen || cc.hiddenFrom(v)
			}
		}
	}
	for _, h := range e.ev.Hits {
		if h.Target == cb.ID {
			listed, unseen = true, unseen || e.spellTargetUnseen(v, h, cb)
		}
	}
	return listed, unseen
}

// fallBack takes Prone off those a fall of the undone action put it on.
func (u *undoer) fallBack(ctx context.Context, fell []string) error {
	if len(fell) == 0 {
		return nil
	}
	cs, err := listCombatants(ctx, u.c)
	if err != nil {
		return err
	}
	for _, id := range fell {
		if who, ok := combatantByID(cs, id); ok {
			if err := u.setConditionsBack(ctx, id, contestrule.WithoutCondition(who.Conditions, contestrule.CondProne)); err != nil {
				return err
			}
		}
	}
	return nil
}

// appendOnce is list with key in it once.
func appendOnce(list []string, key string) []string {
	if slices.Contains(list, key) {
		return list
	}
	return append(list, key)
}
