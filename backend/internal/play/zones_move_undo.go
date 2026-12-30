package play

// The undo of a move of an area by hand, and of the master's edit of who is in one. The move's event keeps what stood before it (the area's place and marks, and
// what each creature its catches reached had) and what the catches opened; the undo puts all of it back in one step. An action
// that carries a creature into an area, and the answer to the save it then asks, keep the same, with marks in place of the area's.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
)

// zoneMoveUndo is what an undo puts back of a move of an area by hand, of an action or of the answer to a catch's save.
type zoneMoveUndo = zonemove.Undo[hpState]

// zoneMoveShot is what stood before the areas did anything, to tell what they changed.
type zoneMoveShot struct {
	place          zonemove.Place
	creatures      []zonemove.Creature[hpState]
	effects        []string
	lines, windows int
	marked         []zonemove.Mark
	answered       string
	pendings       []string // the damages an end of turn's effects opened
}

// shootZoneMove reads what a move of the zone may change, before it changes anything.
func shootZoneMove(ctx context.Context, c *combatTx, z *zone) (zoneMoveShot, error) {
	creatures, effects, err := zoneMoveReach(ctx, c)
	place := zonemove.At(z.row.ID, z.origin(), z.laid, maps.Clone(z.marks))
	place.Members = z.members
	return zoneMoveShot{
		place:     place,
		creatures: creatures, effects: effects, lines: len(c.zoneOut), windows: len(c.reactionNotes),
	}, err
}

// zoneMoveReach reads what the catches of a move may change: the creatures and the effects on them. An end of turn
// may change a character's hit points too, so its shot reads them.
func zoneMoveReach(ctx context.Context, c *combatTx) ([]zonemove.Creature[hpState], []string, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	var sheets map[string]hpState
	if c.ending != nil || c.kind == eventLastingSaved { // and so may the answer to a save
		if sheets, _, err = c.svc.hpSnapshot(ctx, c); err != nil {
			return nil, nil, err
		}
	}
	creatures := make([]zonemove.Creature[hpState], len(cs))
	for i, o := range cs {
		creatures[i] = zonemove.Creature[hpState]{ID: o.ID, Conditions: o.Conditions, Economy: zonemove.Economy{Action: o.ActionUsed, Bonus: o.BonusActionUsed}}
		if holdsHP(o) {
			creatures[i].HP = new(hpOf(o))
		} else if hp, ok := sheets[o.ID]; ok {
			creatures[i].HP = &hp
		}
	}
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("list the effects: %w", err)
	}
	effects := make([]string, len(rows))
	for i, r := range rows {
		effects[i] = r.ID
	}
	return creatures, effects, nil
}

// changes is what the move changed since the shot, and marks the lines its catches left as the move's.
func (b zoneMoveShot) changes(ctx context.Context, c *combatTx) (*zoneMoveUndo, error) {
	creatures, effects, err := zoneMoveReach(ctx, c)
	if err != nil {
		return nil, err
	}
	out := zonemove.Changed(b.place, b.creatures, creatures, hpState.same)
	out.Effects, out.Marked, out.Answered = zonemove.Opened(b.effects, effects), b.marked, b.answered
	out.Pendings = append(out.Pendings, b.pendings...)
	for i := b.lines; i < len(c.zoneOut); i++ {
		c.zoneOut[i].ev.ByZoneMove = true
		if pending := c.zoneOut[i].ev.Pending; pending != "" {
			out.Pendings = append(out.Pendings, pending)
		}
	}
	for _, n := range c.reactionNotes[b.windows:] {
		if n.opened {
			out.Windows = append(out.Windows, n.window.ID)
		}
	}
	return out, nil
}

// takenBack says the change's event is taken back: its kind has an undo, or it keeps what the areas did, as an answer does.
func (c *combatTx) takenBack() bool { return slices.Contains(undoableKinds, c.kind) || c.caught != nil }

// areaAnswer says the change answers an area's save that keeps what it does for the action that asked.
func (c *combatTx) areaAnswer() bool { return c.caught != nil && c.caught.answered != "" }

// shootCaught takes the shot, when wanted and not taken yet, before the areas do anything because of the change.
func shootCaught(ctx context.Context, c *combatTx, wanted bool) error {
	if !wanted || c.caught != nil {
		return nil
	}
	b, err := shootZoneMove(ctx, c, &zone{})
	b.lines = 0 // the lines the action queued before its first shot are its areas' too
	c.caught = &b
	return err
}

// keepCaught puts in the change's event what the areas did since the shot. A move by hand keeps its own.
func keepCaught(ctx context.Context, c *combatTx, payload any) (any, error) {
	ev, ok := payload.(actionEvent)
	if !ok || c.caught == nil || ev.ZoneMove != nil {
		return payload, nil
	}
	var err error
	ev.ZoneMove, err = c.caught.changes(ctx, c)
	if err == nil && c.kind == eventLastingSaved && ev.Pending != "" { // the damage of the answer itself
		ev.ZoneMove.Pendings = append(ev.ZoneMove.Pendings, ev.Pending)
	}
	ev.ByZoneMove = c.areaAnswer()
	if err == nil && c.kind == eventLastingSaved && !ev.ByZoneMove {
		ev.ZoneMove.Conditions = nil // the effects that come back give them again
	}
	if c.ending != nil && turnEnd(c.kind) && ev.ZoneMove != nil {
		ev.ZoneMove.Economy = nil  // the turn's own snaps give the actions back
		if ev.ZoneMove.Nothing() { // an end of turn that reached nobody says nothing of it
			ev.ZoneMove = nil
		}
	}
	return ev, err
}

// catchesBack takes back what the areas did because of the event, if the hit points are still the ones they left. An
// end of turn keeps there every hit point it changed, the temporary ones among them.
// An area's answer keeps in its event what it ended too, so it goes back as an action does (takeBack).
func (s *Service) catchesBack(ctx context.Context, c *combatTx, run *undoRun, kind string, ev actionEvent) error {
	if ev.ZoneMove == nil || kind == eventZoneMoved || kind == eventZoneMembersSet { // those are the move itself
		return s.tiredBack(ctx, c, run, ev.Turn)
	}
	if err := s.checkHolds(ctx, c, actionEvent{Holds: ev.ZoneMove.Left}); err != nil {
		return err
	}
	if kind == eventLastingSaved && ev.Target != "" {
		vitals, err := s.takeBack(ctx, c, kind, ev)
		run.vitals = append(run.vitals, vitals...)
		return err
	}
	if err := s.tiredBack(ctx, c, run, ev.Turn); err != nil { // the maximum comes back before the hit points under it
		return err
	}
	if kind == eventTurnPartEnded && ev.Turn != nil { // the end renamed the part's marks to the next member: named back first
		if err := setCurrent(ctx, c, ev.Turn.Current, ev.Turn.Round, c.enc.CurrentCombatantID); err != nil {
			return err
		}
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	u := &undoer{s: s, c: c, cs: cs}
	err = u.zoneMoveBack(ctx, ev)
	run.vitals = append(run.vitals, u.vitals...)
	if kind == eventLastingSaved && ev.Secret {
		run.answer = &ev // told to no more than the answer was
	}
	return err
}

// effectSaved undoes the answer to a save: an area's catch (zoneAnswerBack gives its roll back), or what an effect's paid.
func (u *undoer) effectSaved(ctx context.Context, ev actionEvent) error {
	if ev.Target != "" {
		return u.zoneMoveBack(ctx, ev)
	}
	if who, ok := u.find(ev.Actor); ok {
		return u.rollPaidBack(ctx, who, ev)
	}
	return nil
}

// zoneMoveBack puts an area moved by hand back where it stood, with its marks, and takes back what its catches did and
// what the caster spent.
func (u *undoer) zoneMoveBack(ctx context.Context, ev actionEvent) error {
	m := ev.ZoneMove
	if m == nil {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOTHING_TO_UNDO, "this move cannot be undone")
	}
	for _, step := range []func(context.Context, *zoneMoveUndo) error{u.zoneOpenedBack, u.zoneCreaturesBack, u.zonePlaceBack} {
		if err := step(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

// zoneOpenedBack takes away the questions, the damages and the effects the move opened.
func (u *undoer) zoneOpenedBack(ctx context.Context, m *zoneMoveUndo) error {
	for _, id := range m.Windows { // before the damages they may be about
		if err := u.c.q.DeleteUnansweredZoneMoveWindow(ctx, playdb.DeleteUnansweredZoneMoveWindowParams{ID: id, EncounterID: u.c.enc.ID}); err != nil {
			return fmt.Errorf("take the questions of the move away: %w", err)
		}
	}
	for _, id := range m.Pendings {
		if err := u.c.q.DeletePendingDamage(ctx, id); err != nil {
			return fmt.Errorf("delete the pending damage: %w", err)
		}
	}
	var targets []string
	rows, err := u.c.q.ListLastingEffects(ctx, u.c.enc.ID)
	if err != nil {
		return fmt.Errorf("list the effects: %w", err)
	}
	for _, st := range rows {
		if !slices.Contains(m.Effects, st.ID) {
			continue
		}
		if err := u.c.q.DeleteLastingEffect(ctx, st.ID); err != nil {
			return fmt.Errorf("take the effects of the move away: %w", err)
		}
		targets = append(targets, st.CombatantID)
	}
	return u.s.refreshCombatants(ctx, u.c, targets...)
}

// zoneCreaturesBack puts back the hit points, the conditions and the economy the move changed.
func (u *undoer) zoneCreaturesBack(ctx context.Context, m *zoneMoveUndo) error {
	for _, who := range u.cs {
		if err := u.zoneCreatureBack(ctx, who, m); err != nil {
			return err
		}
	}
	return nil
}

func (u *undoer) zoneCreatureBack(ctx context.Context, who playdb.Combatant, m *zoneMoveUndo) error {
	if hp, ok := m.HP[who.ID]; ok {
		if err := u.putHitPoints(ctx, who, hp); err != nil {
			return err
		}
	}
	if before, ok := m.Conditions[who.ID]; ok {
		if err := u.setConditionsBack(ctx, who.ID, before); err != nil {
			return err
		}
	}
	if e, ok := m.Economy[who.ID]; ok {
		return u.setEconomy(ctx, who, e.Action, e.Bonus, who.ReactionUsed, who.Dashed)
	}
	return nil
}

// zonePlaceBack puts the area back on its squares, or its list without a map, with the turns it had caught each creature on.
func (u *undoer) zonePlaceBack(ctx context.Context, m *zoneMoveUndo) error {
	for _, k := range m.Marked {
		if err := unmarkZoneHit(ctx, u.c, k.Zone, k.Who, k.Turn, k.Was); err != nil {
			return err
		}
	}
	if m.Zone == "" {
		return nil // the catches of an action, or of its answer, moved no area
	}
	row, err := u.c.q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: m.Zone, EncounterID: u.c.enc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the move ended its own area (it dropped the caster): it stays ended, as in the undo of a damage
	}
	if err != nil {
		return fmt.Errorf("find the spell zone: %w", err)
	}
	z, ok := readZone(row)
	if !ok {
		return nil
	}
	if m.Members != nil {
		err = z.setMembers(ctx, u.c, *m.Members)
	} else {
		err = z.place(ctx, u.c, m.Origin(), m.Squares())
	}
	if err != nil {
		return err
	}
	z.marks = map[string]string{}
	maps.Copy(z.marks, m.Marks)
	return z.writeMarks(ctx, u.c)
}

// takeBackZoneMoveCompanions takes back what goes with the catches the event keeps: the concentrations their damage ended,
// wherever the lines of the other catches put them, and the lines they left.
func (s *Service) takeBackZoneMoveCompanions(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, last playdb.ListRecentSessionEventsRow, ev actionEvent) error {
	if ev.ZoneMove == nil {
		return nil
	}
	at := slices.IndexFunc(recent, func(e playdb.ListRecentSessionEventsRow) bool { return e.ID == last.ID })
	for i, row := range recent {
		if i > at && !slices.Contains(run.alsoUndone, row.ID) {
			if end, ok := concentrationEndOf(row, ev.ZoneMove.Pendings...); ok {
				if err := s.takeBackOlder(ctx, c, run, row, end); err != nil {
					return err
				}
				continue
			}
		}
		if leftByZoneMove(ev.ZoneMove, row, i < at) && !slices.Contains(run.alsoUndone, row.ID) {
			run.alsoUndone = append(run.alsoUndone, row.ID)
		}
	}
	return nil
}

// leftByZoneMove says the event is a line the catches of the move left, newer or older than the move's own event.
func leftByZoneMove(m *zoneMoveUndo, row playdb.ListRecentSessionEventsRow, newer bool) bool {
	line, err := readEvent(row.Payload)
	if err != nil {
		return false
	}
	if newer {
		return row.Kind == eventZoneTriggered && line.ByZoneMove
	}
	return row.Kind == eventLastingAdded && line.Lasting != nil &&
		slices.ContainsFunc(line.Lasting.Effects, func(id string) bool { return slices.Contains(m.Effects, id) })
}
