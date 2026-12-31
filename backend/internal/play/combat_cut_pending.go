package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/play/cutting"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/rules/reaction"
)

// The line of a Cutting Words that cut a held roll. The bard's answer is written first, so it cannot say what the roll became when
// the roller is asked about it (a halfling's Lucky, a Bardic Inspiration die), and no line of an earlier answer can when another
// bard cuts the same roll after it. So every answer that takes a die off is marked when it is written (Asked, with the hold's group
// and its own die), the event that ends the roll names the group (CutGroup), and the log joins them when it reads: until then the
// line says nothing of the roll, and then each reads the total before and after its own die, in the order the bards answered,
// but for the last line of a damage (or its only one), which ends on what the pending damage is kept as (cutting.Chain).
// completeAnswers fills the line of a lone cut at once. No event is ever changed.

// answersOf are the answers of this change that belong to the windows of a held action.
func answersOf(c *combatTx, windows []playdb.ReactionWindow) []answeredRef {
	return slices.DeleteFunc(slices.Clone(c.answered), func(ref answeredRef) bool {
		return !slices.ContainsFunc(windows, func(w playdb.ReactionWindow) bool { return w.ID == ref.window })
	})
}

// cutGroupOfAnswer is the group of the reaction hold behind the roll that the answer being run settles, "" when the roll was no
// replay of a held action. The hold of the roll is marked as a window's and keeps the key of the request the window held; the
// event that held that request, written under the key, names the group.
func (s *Service) cutGroupOfAnswer(ctx context.Context, c *combatTx) (string, error) {
	reply, answering := heldReplyOf(ctx)
	if !answering {
		return "", nil
	}
	h, err := newHeldStores(c.q).byIDOf(ctx, holdRef{Campaign: c.session.CampaignID, ID: reply.holdID})
	if err != nil {
		return "", fmt.Errorf("find the held roll: %w", err)
	}
	if !h.Window {
		return "", nil
	}
	_, group, err := heldEventOf(ctx, c.q, c.session.ID, h.Key)
	return group, err
}

// heldEventOf is the event that held the roll a window's hold keeps, written under its key, and the group of the reaction hold it
// names: "" when no event holds the roll, and then there is nothing to complete.
func heldEventOf(ctx context.Context, q *playdb.Queries, sessionID, key string) (actionEvent, string, error) {
	row, err := q.GetSessionEventByIdempotencyKey(ctx, playdb.GetSessionEventByIdempotencyKeyParams{GameSessionID: sessionID, IdempotencyKey: &key})
	if errors.Is(err, pgx.ErrNoRows) {
		return actionEvent{}, "", nil
	}
	if err != nil {
		return actionEvent{}, "", fmt.Errorf("find the event that held the roll: %w", err)
	}
	held, err := readEvent(row.Payload)
	if err != nil {
		return held, "", fmt.Errorf("read the event that held the roll: %w", err)
	}
	if held.Reaction == nil || !held.Reaction.Hold {
		return held, "", nil
	}
	return held, held.Reaction.Group, nil
}

// noteCheckCut keeps the total of a check a die came off, for the check's event: group is the answer's, "" for a replay, whose
// hold says it. A check nothing came off is not noted.
func (c *combatTx) noteCheckCut(group string, total int32) {
	if c.replay != nil && c.replay.reduction > 0 {
		group = c.replay.hold.GroupID
	}
	if group != "" {
		c.cutCheck, c.cutCheckTotal = group, total
	}
}

// nameCheckCut names on the event of a check the group that cut it and the total it came to, which the event says nowhere else.
func (c *combatTx) nameCheckCut(ev actionEvent) actionEvent {
	if ev.Contest != nil && c.cutCheck != "" {
		ev.CutGroup, ev.CutTotal = c.cutCheck, c.cutCheckTotal
	}
	return ev
}

// answeredCut is the group of the windows that cut the roll the answer being run settles and what they took off it: "" and 0 when
// none did.
func (s *Service) answeredCut(ctx context.Context, c *combatTx) (string, int, error) {
	group, err := s.cutGroupOfAnswer(ctx, c)
	if err != nil || group == "" {
		return "", 0, err
	}
	windows, err := c.q.ListReactionWindowsOfGroup(ctx, playdb.ListReactionWindowsOfGroupParams{EncounterID: c.enc.ID, GroupID: group})
	if err != nil {
		return "", 0, fmt.Errorf("list the windows of a held roll: %w", err)
	}
	cut := int(replayStateOf(playdb.ReactionHold{}, windows).reduction)
	if cut == 0 {
		return "", 0, nil
	}
	return group, cut, nil
}

// cutJoin is the roll that ended a cut one, and the answer as it reads once the roll is written.
type cutJoin struct {
	by   actionEvent
	done *reactionEvent
}

// cutFinal is the event that ended the roll of a group of cuts, with its ID and the kind of its numbers (cutNumbersOf).
type cutFinal struct {
	id, kind string
	ev       actionEvent
}

// registerCut remembers an answer that waits for the roll of its group.
func (b *logBuilder) registerCut(entry *logEntry) {
	re := entry.ev.Reaction
	if re.Asked && re.Group != "" && re.Kind == string(reaction.CuttingWords) {
		b.byCut[re.Group] = append(b.byCut[re.Group], entry)
	}
}

// registerWaits remembers an answer a later event completes: a cut's roll, or the damage of a Rebuke's typed fire.
func (b *logBuilder) registerWaits(entry *logEntry) {
	b.registerCut(entry)
	if entry.ev.Reaction.Owed {
		b.byPending[entry.ev.Pending] = entry
	}
}

// noteCut remembers an event that ends the wait of a group of cuts: the roll's own event, or the drop of the held action.
func (b *logBuilder) noteCut(id, eventKind string, ev actionEvent) {
	if ev.CutGroup != "" {
		kind := "attack"
		switch eventKind {
		case eventSpellCast:
			kind = "cast"
		case eventDamageRolled:
			kind = "damage"
		case eventContestStarted, eventContestResolved, eventHideAttempted:
			kind = "check"
		}
		b.finals[ev.CutGroup] = cutFinal{id: id, kind: kind, ev: ev}
	}
	if re := ev.Reaction; re != nil && re.Kind == reactionHeldDropped {
		b.dropped[re.Group] = id
	}
}

// joinCuts lands the end of each group's roll on the lines of its cuts, once every event is read: the last bard's answer is written
// after the roll it released. The lines host that event, so that their number moves with it, and read what the roll became, each
// with its own totals (cutting.Chain). A dropped action and a roll with no numbers (a cast of several rays at one target) leave
// their lines never rolled. An undone roll is not read, and its lines wait again.
func (b *logBuilder) joinCuts() {
	for group, hosts := range b.byCut {
		if id, ok := b.dropped[group]; ok {
			neverRoll(hosts, id)
			continue
		}
		final, ok := b.finals[group]
		if !ok {
			continue
		}
		first, ok := hosts[0].ev.Reaction.completedBy(final.kind, final.ev)
		if !ok {
			neverRoll(hosts, final.id)
			continue
		}
		dice := make([]int32, len(hosts))
		for i, host := range hosts {
			dice[i] = host.ev.Reaction.Reduction
		}
		for i, step := range cutting.Chain(final.kind == "damage", first.Before, first.After, dice) {
			done, _ := hosts[i].ev.Reaction.completedBy(final.kind, final.ev)
			done.Before, done.After = step.Before, step.After
			hosts[i].hosts = append(hosts[i].hosts, final.id)
			hosts[i].cut = &cutJoin{by: final.ev, done: &done}
		}
	}
}

// neverRoll ends the wait of lines whose roll is never written, on the event that says so.
func neverRoll(hosts []*logEntry, id string) {
	for _, host := range hosts {
		host.hosts, host.neverRolled = append(host.hosts, id), true
	}
}

// cutNumbers are the numbers a Cutting Words answer reads once the roll it cut is written.
type cutNumbers struct {
	outcome       string
	ac            int32
	before, after int32
}

// cutNumbersOf is the one rule of those numbers, by the kind of the roll: a weapon attack's outcome, armor class and total, the one
// roll of a spell attack's ("cast"), a damage's amount (the pending damage as it is kept) or a check's total. After is the total, before the total with the die back on
// it. ok is false when the rule says nothing: a cast with no single hit (a spell that rolled no attack, or several rays) completes
// nothing.
func cutNumbersOf(kind string, final actionEvent, reduction int32) (cutNumbers, bool) {
	switch kind {
	case "attack":
		return cutNumbers{final.Outcome, final.TargetAC, final.Total + reduction, final.Total}, true
	case "cast":
		if len(final.Hits) != 1 {
			return cutNumbers{}, false
		}
		h := final.Hits[0]
		return cutNumbers{h.Outcome, h.TargetAC, h.Total + reduction, h.Total}, true
	case "damage":
		return cutNumbers{"", 0, max(final.CutTotal, 0), final.Amount}, true
	case "check":
		return cutNumbers{"", 0, final.CutTotal + reduction, final.CutTotal}, true
	}
	return cutNumbers{}, false
}

// fill writes the numbers of a roll on the answer.
func (r *reactionEvent) fill(n cutNumbers) {
	r.Outcome, r.AC, r.Before, r.After = n.outcome, n.ac, n.before, n.after
}

// dropWaiting reads an event that forgets held rolls: the removal of a combatant (forgetHoldsOf drops its holds) and the end of the
// combat. The lines of that roller (every roller at the end) never get a roll, and a completed one is not read as waiting (reactionFor).
func (b *logBuilder) dropWaiting(kind string, ev actionEvent) {
	if kind != eventCombatantRemoved && kind != eventEncounterEnded {
		return
	}
	for _, hosts := range b.byCut {
		for _, host := range hosts {
			if kind == eventEncounterEnded || host.ev.Target == ev.Actor {
				host.neverRolled = true
			}
		}
	}
}

// completedBy is the answer as it reads once the roll it cut is known.
// The numbers are cutNumbersOf's, for the kind the roll's own event says (a spell_cast is a cast).
func (r reactionEvent) completedBy(kind string, final actionEvent) (reactionEvent, bool) {
	n, ok := cutNumbersOf(kind, final, r.Reduction)
	if !ok {
		return r, false
	}
	r.fill(n)
	r.Asked = false
	return r, true
}

// reactionFor is the answer as the viewer reads it: the event's own while the roll it waits for is not written or the viewer does not hear
// of that event, else the completed one. The viewer who hears nothing of the roll (a hidden roller's, a fogged one's) reads
// no more than the others did before it.
func (e *logEntry) reactionFor(v combatViewer) *reactionEvent {
	if e.cut != nil && e.cut.by.heardBy(v) {
		return e.cut.done
	}
	if e.cut == nil && e.neverRolled {
		gone := *e.ev.Reaction
		gone.NeverRolled = true
		return &gone
	}
	return e.ev.Reaction
}
