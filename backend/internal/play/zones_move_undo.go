package play

// The undo of a move of an area by hand. The move's event keeps what stood before it (the area's place and marks, and
// what each creature its catches reached had) and what the catches opened; the undo puts all of it back in one step.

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

// zoneMoveUndo is what the undo of a move of an area by hand puts back.
type zoneMoveUndo struct {
	zonemove.Place
	// HP, Conditions and Economy are what the creatures the move changed had before it.
	HP         map[string]hpState     `json:"hp,omitempty"`
	Conditions map[string][]string    `json:"conditions,omitempty"`
	Economy    map[string]zoneEconomy `json:"economy,omitempty"`
	// Effects, Pendings and Windows are the effects, the damages and the questions the move opened.
	Effects  []string `json:"effects,omitempty"`
	Pendings []string `json:"pending_ids,omitempty"`
	Windows  []string `json:"window_ids,omitempty"`
}

// zoneEconomy is the action and the bonus action of a creature before a move changed them.
type zoneEconomy struct {
	Action bool `json:"action_used,omitempty"`
	Bonus  bool `json:"bonus_action_used,omitempty"`
}

// zoneMoveShot is what stood before a move, to tell what it changed.
type zoneMoveShot struct {
	place          zonemove.Place
	cs             []playdb.Combatant
	effects        []string
	lines, windows int
}

// shootZoneMove reads what a move of the zone may change, before it changes anything.
func shootZoneMove(ctx context.Context, c *combatTx, z *zone) (zoneMoveShot, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return zoneMoveShot{}, err
	}
	effects, err := effectIDs(ctx, c)
	if err != nil {
		return zoneMoveShot{}, err
	}
	return zoneMoveShot{
		place: zonemove.At(z.row.ID, z.origin(), z.squares, maps.Clone(z.marks)),
		cs:    cs, effects: effects, lines: len(c.zoneOut), windows: len(c.reactionNotes),
	}, nil
}

func effectIDs(ctx context.Context, c *combatTx) ([]string, error) {
	rows, err := c.q.ListLastingEffects(ctx, c.enc.ID)
	if err != nil {
		return nil, fmt.Errorf("list the effects: %w", err)
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	return ids, nil
}

// changes is what the move changed since the shot, and marks the lines its catches left as the move's.
func (b zoneMoveShot) changes(ctx context.Context, c *combatTx) (*zoneMoveUndo, error) {
	out := &zoneMoveUndo{Place: b.place, HP: map[string]hpState{}, Conditions: map[string][]string{}, Economy: map[string]zoneEconomy{}}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	for _, was := range b.cs {
		if now, ok := combatantByID(cs, was.ID); ok {
			out.note(was, now)
		}
	}
	effects, err := effectIDs(ctx, c)
	if err != nil {
		return nil, err
	}
	out.Effects = slices.DeleteFunc(effects, func(id string) bool { return slices.Contains(b.effects, id) })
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

// note keeps what a creature had before the move, for what the move changed of it.
func (m *zoneMoveUndo) note(was, now playdb.Combatant) {
	if holdsHP(was) && !hpOf(was).same(hpOf(now)) {
		m.HP[was.ID] = hpOf(was)
	}
	if !slices.Equal(was.Conditions, now.Conditions) {
		m.Conditions[was.ID] = append([]string{}, was.Conditions...)
	}
	if was.ActionUsed != now.ActionUsed || was.BonusActionUsed != now.BonusActionUsed {
		m.Economy[was.ID] = zoneEconomy{Action: was.ActionUsed, Bonus: was.BonusActionUsed}
	}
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
		if err := u.setHP(ctx, who, hp); err != nil {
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

// zonePlaceBack puts the area back on its squares, with the turns it had caught each creature on.
func (u *undoer) zonePlaceBack(ctx context.Context, m *zoneMoveUndo) error {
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
	if err := z.place(ctx, u.c, m.Origin(), m.Squares()); err != nil {
		return err
	}
	z.marks = map[string]string{}
	maps.Copy(z.marks, m.Marks)
	return z.writeMarks(ctx, u.c)
}

// takeBackZoneMoveCompanions takes back what goes with a move by hand: the concentrations its damage ended, wherever the
// lines of its other catches put them, and the lines its catches left.
func (s *Service) takeBackZoneMoveCompanions(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, last playdb.ListRecentSessionEventsRow, ev actionEvent) error {
	if ev.ZoneMove == nil {
		return nil
	}
	at := slices.IndexFunc(recent, func(e playdb.ListRecentSessionEventsRow) bool { return e.ID == last.ID })
	for i, row := range recent {
		if i > at {
			if end, ok := concentrationEndOf(row, ev.ZoneMove.Pendings...); ok {
				if err := s.takeBackOlder(ctx, c, run, row, end); err != nil {
					return err
				}
				continue
			}
		}
		if ev.ZoneMove.left(row, i < at) {
			run.alsoUndone = append(run.alsoUndone, row.ID)
		}
	}
	return nil
}

// left says the event is a line the catches of the move left, newer or older than the move's own event.
func (m *zoneMoveUndo) left(row playdb.ListRecentSessionEventsRow, newer bool) bool {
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
