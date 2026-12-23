package play

import (
	"context"
	"slices"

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

// hostSecond puts the second damage of an event on the attack's entry, so that its apply and discard land there.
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
	host.second, host.pend = two, map[string]*damageLog{two.Pending: {status: status, hit: hits[0], roll: roll}}
	b.byPending[two.Pending] = host
}

// fillSecond adds the second creature to the attack's line of a reader who may have it.
func (e *logEntry) fillSecond(c *logViewing, out *playv1.CombatLogEntry) {
	if e.second == nil {
		return
	}
	who, known := c.byID[e.second.Target]
	if known && e.second.ReadBy(c.v.master, c.v.userID, who.Hidden) {
		out.SecondCreature = &playv1.CombatLogSecondCreature{TargetId: who.ID, TargetLabel: who.Label, Damage: e.pend[e.second.Pending].view(c.v, c.actor, who)}
	}
}

// takeBackStandingSecond takes back, with the attack, the second damage a take-out left standing: no second damage outlives
// its hit. The take-out's event keeps its hit and names the roll, before which its concentration ended.
func (s *Service) takeBackStandingSecond(ctx context.Context, c *combatTx, run *undoRun, recent []playdb.ListRecentSessionEventsRow, pending string) error {
	var made actionEvent
	if !slices.ContainsFunc(recent, func(row playdb.ListRecentSessionEventsRow) bool {
		ev, err := readEvent(row.Payload)
		made = ev
		return err == nil && row.Kind == eventDamagePartRemoved && ev.Pending == pending && ev.Second != nil
	}) {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	u := &undoer{s: s, c: c, cs: cs}
	for _, h := range made.Settled {
		if err := u.hitRolledBack(ctx, h); err != nil {
			return err
		}
	}
	run.vitals = append(run.vitals, u.vitals...)
	if err := c.q.DeletePendingDamage(ctx, made.Second.Pending); err != nil {
		return err
	}
	at := slices.IndexFunc(recent, func(row playdb.ListRecentSessionEventsRow) bool { return row.ID == made.Undone })
	if at < 0 {
		return nil
	}
	return s.takeBackEndedConcentration(ctx, c, run, recent, recent[at], made.Second.Pending)
}
