package play

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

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
		if two.Status == pendingRolled || (two.Status == pendingApplied && ev.Settled[0].Applied) {
			f.carried, f.carriedFrom = &ev, row.ID
		}
		return nil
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
	made.Holds = maps.Clone(f.carried.Holds)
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
