package play

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/seconddmg"
)

// standingSecond is the second damage of a roll with its hit, for the event of a take-out that leaves it standing.
func standingSecond(rolled actionEvent) (*seconddmg.Roll, []damageHit) {
	i := slices.IndexFunc(rolled.Settled, func(h damageHit) bool { return rolled.Second != nil && h.Pending == rolled.Second.Pending })
	if i < 0 {
		return nil, nil
	}
	return rolled.Second, []damageHit{rolled.Settled[i]}
}

// hostSecond puts the second damage of an event on the attack's entry, so that its apply and discard land there, and
// the ones that came before a take-out: the event of the roll that hosted it then is gone.
func (b *logBuilder) hostSecond(host *logEntry, ev actionEvent) {
	two, hits := standingSecond(ev)
	if two == nil {
		return
	}
	status := playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_ROLLED
	if hits[0].Applied {
		status = playv1.PendingDamageStatus_PENDING_DAMAGE_STATUS_APPLIED
	}
	roll := &actionEvent{DiceCount: two.Count, DiceSides: two.Sides, Modifier: two.Bonus, Faces: two.Faces, Total: two.Total, Physical: two.Physical, DamageType: two.DamageType, CountedDice: two.Counted}
	host.second, host.pend = two, map[string]*damageLog{two.Pending: {status: status, hit: hits[0], roll: roll, rerolled: two.RerolledProto()}}
	b.byPending[two.Pending] = host
	for _, x := range b.early[two.Pending] {
		host.hosts = append(host.hosts, x.id)
		host.land(x.kind, x.ev)
	}
	delete(b.early, two.Pending)
}

// earlyDamage is an apply or a discard of a damage no line holds yet.
type earlyDamage struct {
	id, kind string
	ev       actionEvent
}

// secondWasRead says the reader may ever have the second creature: a player does not have one that was hidden when it
// was rolled, or that they did not see then.
func (e *logEntry) secondWasRead(v combatViewer) bool {
	two := e.second
	return two != nil && v.sees(playdb.Combatant{Hidden: two.Hidden}) && (actionEvent{Fogged: two.Fogged, SeenBy: two.SeenBy}).seenByViewer(v)
}

// readsSecond says the reader's line has the second creature now: who is the creature as it stands, when it is there.
func (e *logEntry) readsSecond(v combatViewer, who playdb.Combatant, known bool) bool {
	return known && e.secondWasRead(v) && v.sees(playdb.Combatant{Hidden: who.Hidden})
}

// unreadSeconds are the second damages whose line has no second creature for the reader: a change to one of them moves
// nothing they read.
func unreadSeconds(entries []*logEntry, v combatViewer, cs []playdb.Combatant) map[string]bool {
	unread := map[string]bool{}
	for _, e := range entries {
		if e.second == nil {
			continue
		}
		if who, known := combatantByID(cs, e.second.Target); !e.readsSecond(v, who, known) {
			unread[e.second.Pending] = true
		}
	}
	return unread
}

// fillSecond adds the second creature to the attack's line of a reader who may have it.
func (e *logEntry) fillSecond(c *logViewing, out *playv1.CombatLogEntry) {
	if e.second == nil {
		return
	}
	if who, known := c.byID[e.second.Target]; e.readsSecond(c.v, who, known) {
		out.SecondCreature = &playv1.CombatLogSecondCreature{TargetId: who.ID, TargetLabel: who.Label, Damage: e.pend[e.second.Pending].view(c.v, c.actor, who)}
	}
}

// A take-out leaves the second damage standing and ends the undo chain. The roll of the awaited sum then carries it
// (Carries), so that the undo of that roll takes it back with the hit's: no second damage outlives the roll of its hit.

// findCarried reads the second damage the take-out left standing on the damage that awaits its sum. One the master has
// applied or discarded by himself since is settled, and no roll carries it.
func (f *damageFlow) findCarried(ctx context.Context) error {
	if f.p.Status != pendingAwaitingGroupSum {
		return nil
	}
	recent, err := f.c.q.ListRecentSessionEvents(ctx, playdb.ListRecentSessionEventsParams{GameSessionID: f.c.session.ID, Limit: recentEvents})
	if err != nil {
		return fmt.Errorf("read the latest events: %w", err)
	}
	for _, row := range recent {
		ev, err := readEvent(row.Payload)
		if err != nil || row.Kind != eventDamagePartRemoved || ev.Pending != f.p.ID || ev.Second == nil {
			continue
		}
		two, err := f.c.q.GetPendingDamage(ctx, playdb.GetPendingDamageParams{EncounterID: f.c.enc.ID, ID: ev.Second.Pending})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("find the second creature's damage: %w", err)
		}
		if two.Status != pendingRolled && (two.Status != pendingApplied || !ev.Settled[0].Applied) {
			return nil
		}
		same, err := f.s.asLeft(ctx, f.c, ev.SecondWake)
		if same {
			f.carried, f.carriedFrom = &ev, row.ID
		}
		return err
	}
	return nil
}

// carrySecond puts on the event of the roll the second damage it carries, with its hit and the hit points it left.
func (f *damageFlow) carrySecond() {
	if f.carried == nil {
		return
	}
	made := &f.out.made
	made.Second, made.SecondRoll, made.Carries = f.carried.Second, f.carried.SecondRoll, f.carriedFrom
	made.Settled = append(made.Settled, f.carried.Settled...)
	made.SecondWake = f.carried.SecondWake
}

// wake is what a damage did beyond its pending damage, which the undo of its roll puts back. The event's own fields of the
// same names are the hit's alone; the second creature's damage keeps its own here.
type wake struct {
	Holds         map[string]hpState      `json:"holds,omitempty"`
	Restore       []playdb.CombatantState `json:"restore,omitempty"`
	EndedLines    []string                `json:"ended_lines,omitempty"`
	FollowUps     []effectRef             `json:"follow_ups,omitempty"`
	FollowUpLines []string                `json:"follow_up_lines,omitempty"`
	TempCleared   []tempCleared           `json:"temp_cleared,omitempty"`
}

// wakeSoFar is what the change has noted until now, the mark cutWake cuts at.
func (c *combatTx) wakeSoFar() wake {
	return wake{Restore: c.endedEffects, EndedLines: c.endedLines, FollowUps: c.followUps, FollowUpLines: c.followUpLines, TempCleared: c.tempCleared}
}

// cutWake takes what was noted since the mark off the change's lists, into a wake of its own.
func (c *combatTx) cutWake(mark wake) *wake {
	return &wake{
		Restore: cutAt(&c.endedEffects, len(mark.Restore)), EndedLines: cutAt(&c.endedLines, len(mark.EndedLines)),
		FollowUps: cutAt(&c.followUps, len(mark.FollowUps)), FollowUpLines: cutAt(&c.followUpLines, len(mark.FollowUpLines)),
		TempCleared: cutAt(&c.tempCleared, len(mark.TempCleared)),
	}
}

func cutAt[T any](l *[]T, n int) []T {
	tail := slices.Clone((*l)[n:])
	*l = (*l)[:n]
	return tail
}

// splitHolds moves to the second damage's wake the hit points it left: its creature's, and those of whoever lost temporary
// hit points to it. A creature the hit itself changed keeps its hold with the hit (cleared are those the hit took temporary
// hit points off); the second creature's goes with the second damage too.
func (ev *actionEvent) splitHolds(cleared []tempCleared) {
	w := ev.SecondWake
	move := func(id string) {
		held, ok := ev.Holds[id]
		second := id == ev.Second.Target
		if !ok || (!second && ev.hitChanged(id, cleared)) {
			return
		}
		if w.Holds == nil {
			w.Holds = map[string]hpState{}
		}
		w.Holds[id] = held
		if !ev.hitChanged(id, cleared) {
			delete(ev.Holds, id)
		}
	}
	move(ev.Second.Target)
	for _, t := range w.TempCleared {
		move(t.Combatant)
	}
}

// hitChanged says the hit's own damage, or an effect it ended, changed the combatant's hit points.
func (ev *actionEvent) hitChanged(id string, cleared []tempCleared) bool {
	return slices.ContainsFunc(cleared, func(t tempCleared) bool { return t.Combatant == id }) ||
		slices.ContainsFunc(ev.Settled, func(h damageHit) bool {
			return h.Target == id && h.Pending != ev.Second.Pending && h.Applied && h.Amount > 0
		})
}

// keepCleared readies a roll for the take-out of its hit: the temporary hit points the standing second damage took from the
// hit's target stay off it, and the second's wake keeps what it had before the hit, which the undo of the sum gives back.
// A roll that carries the second damage was readied by the first take-out.
func keepCleared(rolled actionEvent) {
	if rolled.Carries != "" || rolled.SecondWake == nil {
		return
	}
	for i, t := range rolled.SecondWake.TempCleared {
		for _, h := range rolled.Settled {
			if h.Target == t.Combatant && h.Pending != rolled.Second.Pending && h.Before != nil {
				rolled.SecondWake.TempCleared[i].Temp, h.Before.Temp = h.Before.Temp, 0
			}
		}
	}
}

// whole is the event with the second damage's wake put with the hit's, as the undo of the roll takes both back.
func (ev actionEvent) whole() actionEvent {
	w := ev.SecondWake
	if w == nil {
		return ev
	}
	holds := map[string]hpState{}
	maps.Copy(holds, ev.Holds)
	maps.Copy(holds, w.Holds)
	ev.Holds, ev.SecondWake = holds, nil
	ev.Restore, ev.EndedLines = slices.Concat(ev.Restore, w.Restore), slices.Concat(ev.EndedLines, w.EndedLines)
	ev.FollowUps, ev.FollowUpLines = slices.Concat(ev.FollowUps, w.FollowUps), slices.Concat(ev.FollowUpLines, w.FollowUpLines)
	// A carried damage came before the roll that carries it: its temporary hit points go back after that roll's own.
	if ev.Carries != "" {
		ev.carriedTemp = w.TempCleared
	} else {
		ev.TempCleared = slices.Concat(ev.TempCleared, w.TempCleared)
	}
	return ev
}

// asLeft says the hit points the second damage left are still there. A creature damaged or healed again since keeps its
// damage, which no roll then carries: carried, it would refuse the undo of the sum for good.
func (s *Service) asLeft(ctx context.Context, c *combatTx, w *wake) (bool, error) {
	if w == nil {
		return true, nil
	}
	err := s.checkHolds(ctx, c, actionEvent{Holds: w.Holds})
	if connect.CodeOf(err) == connect.CodeFailedPrecondition {
		return false, nil
	}
	return err == nil, err
}

// carriedBy notes the take-out whose second damage a damage roll carries: the take-out's own event no longer has it,
// even after that roll is undone.
func carriedBy(carried map[string]bool, kind string, payload []byte) {
	if ev, err := readEvent(payload); err == nil && kind == eventDamageRolled && ev.Carries != "" {
		carried[ev.Carries] = true
	}
}

// takeBackCarriedConcentration gives back the concentration the carried damage ended, filed before the roll that made it.
func (s *Service) takeBackCarriedConcentration(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, ev actionEvent) error {
	at := slices.IndexFunc(recent, func(row playdb.ListRecentSessionEventsRow) bool { return row.ID == ev.SecondRoll })
	if at < 0 || ev.Second == nil {
		return nil
	}
	return s.takeBackEndedConcentration(ctx, c, run, recent, recent[at], ev.Second.Pending)
}
