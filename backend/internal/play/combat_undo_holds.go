package play

import (
	"context"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// An undo writes the "before" of an action back as absolute numbers, so it would erase a change
// made after the action by something that left no event to close the undo chain. The action's
// event keeps the hit points it left (Holds), and the undo checks them before it writes anything.

// same says the two hit point states are the same numbers and the same Wild Shape form.
func (h hpState) same(o hpState) bool {
	if h.HP != o.HP || h.Temp != o.Temp || h.Defeated != o.Defeated {
		return false
	}
	if (h.Shape == nil) != (o.Shape == nil) {
		return false
	}
	return h.Shape == nil || *h.Shape == *o.Shape
}

// hpSnapshot reads the hit points of every combatant of the combat: its own for an NPC or a
// creature, its character's vitals and defeat for a player. A character that cannot be read (dead, gone)
// is left out. The second map has the maximum hit points of the characters.
func (s *Service) hpSnapshot(ctx context.Context, c *combatTx) (map[string]hpState, map[string]int32, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	out, maxes := make(map[string]hpState, len(cs)), map[string]int32{}
	for _, who := range cs {
		if holdsHP(who) {
			out[who.ID] = hpOf(who)
			continue
		}
		if who.CharacterID == "" {
			continue
		}
		v, err := s.vitals.GetVitalsTx(ctx, c.tx, c.session.CampaignID, who.CharacterID)
		if err != nil {
			if connect.CodeOf(err) == connect.CodeNotFound {
				continue
			}
			return nil, nil, err
		}
		st := hpStateOf(v)
		st.Defeated = who.Defeated
		out[who.ID], maxes[who.ID] = st, v.GetHitPointsMax()
	}
	return out, maxes, nil
}

// withHolds keeps in the event of an undoable change the hit points it left on each combatant
// whose hit points it changed. An action that left a combatant's numbers as they were holds none for
// it: its undo writes the same numbers back and a later change to them is not checked. Without a snapshot from before the change it keeps nothing.
func (s *Service) withHolds(ctx context.Context, c *combatTx, payload any) (any, error) {
	ev, ok := payload.(actionEvent)
	if !ok {
		return payload, nil
	}
	ev.OwnBefore = c.ownBefore
	if c.hpBefore == nil {
		return ev, nil
	}
	after, _, err := s.hpSnapshot(ctx, c)
	if err != nil {
		return nil, err
	}
	ev.HPKept = true
	for id, now := range after {
		if before, had := c.hpBefore[id]; had && !before.same(now) {
			if ev.Holds == nil {
				ev.Holds = map[string]hpState{}
			}
			ev.Holds[id] = now
		}
	}
	return ev, nil
}

// checkHolds refuses the undo of an action when a combatant's hit points are no longer the ones
// the action left: the undo would write the "before" over the change. It refuses too when the undo would give a
// concentration back to a combatant at 0 hit points whose hit points it does not write. Nothing has been written yet.
// The refusal names who changed and never the numbers.
func (s *Service) checkHolds(ctx context.Context, c *combatTx, ev actionEvent) error {
	var back []string // who the undo gives a concentration back to
	if ev.ConcBefore+ev.ConcEnded != "" {
		back = append(back, ev.Actor)
	}
	for _, e := range ev.EndedConcentrations {
		back = append(back, e.Combatant)
	}
	if len(ev.Holds)+len(back) == 0 {
		return nil
	}
	now, maxes, err := s.hpSnapshot(ctx, c)
	if err != nil {
		return err
	}
	var changed []string
	for id, held := range ev.Holds {
		// A character's maximum may have dropped since (a level lost): the sheet cut the hit points,
		// nobody wrote them, and the undo cuts its "before" the same way (putVitals).
		if m, ok := maxes[id]; ok {
			held.HP = min(held.HP, m)
		}
		// A combatant that cannot be read now (removed, its character dead or deleted) has changed too.
		if cur, ok := now[id]; !ok || !held.same(cur) {
			changed = append(changed, id)
		}
	}
	changed = append(changed, slices.DeleteFunc(back, func(id string) bool {
		_, held := ev.Holds[id] // a held one was compared above
		cur, ok := now[id]
		return held || !ok || cur.HP != 0
	})...)
	if len(changed) == 0 {
		return nil
	}
	slices.Sort(changed)
	changed = slices.Compact(changed)
	return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_UNDO_TARGET_CHANGED,
		"something changed hit points after the action: nothing was undone",
		func(b *playv1.EncounterBlocked) { b.CombatantIds = changed })
}

// chainUnheld: an action that kept no hit points (no hp_kept) cannot tell what a later correction of the vitals changed,
// so the correction closes the chain when the undo would write them.
func chainUnheld(c chainEvent) chainVerdict {
	ev, ok := c.payload()
	if !ok || ev.HPKept || !slices.Contains(undoableKinds, c.row.Kind) || slices.Contains(leavesHPAlone, c.row.Kind) {
		return chainGoOn
	}
	i := slices.IndexFunc(c.recent, func(e playdb.ListRecentSessionEventsRow) bool {
		return e.ID == c.row.ID || e.Kind == eventCharacterVitalsAdjusted
	})
	if i >= 0 && c.recent[i].Kind == eventCharacterVitalsAdjusted {
		return chainClose
	}
	return chainGoOn
}

// leavesHP says the undo writes no hit points for the combatant: the event kept its holds and holds
// none for it, so the action did not change its numbers and there is nothing to put back. Whatever
// changed them since stays.
func (u *undoer) leavesHP(id string) bool {
	if !u.kept {
		return false
	}
	_, held := u.holds[id]
	return !held
}
