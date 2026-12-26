package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/idem"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonedef"
	"github.com/PuraFome/meuRPG/backend/internal/play/zonemove"
)

// Who is in the area of a combat without a map: the master edits the list, and the caster's own move replaces it.

// SetSpellZoneMembers implements playv1connect.CombatServiceHandler.
func (s *Service) SetSpellZoneMembers(
	ctx context.Context,
	req *connect.Request[playv1.SetSpellZoneMembersRequest],
) (*connect.Response[playv1.SetSpellZoneMembersResponse], error) {
	m, key, encID, err := masterCall(ctx, req.Msg.GetCampaignId(), req.Msg.GetIdempotencyKey(), req.Msg.GetEncounterId())
	if err != nil {
		return nil, err
	}
	zoneID, err := parseCombatID(req.Msg.GetZoneId(), "zone")
	if err != nil {
		return nil, err
	}
	asked, seen := zonedef.OfAPI(req.Msg.GetMembers()), zonedef.OfAPI(req.Msg.GetSeen())
	if !asked.WellFormed() || !seen.WellFormed() {
		return nil, connect.NewError(connect.CodeInvalidArgument, zonemove.ErrList())
	}
	var done actionEvent // what the first call did; a repeated one reads its event
	res, err := s.write(ctx, combatWrite{m: m, key: key, hash: idem.Hash(req.Msg), kind: eventZoneMembersSet, encounterID: encID}, func(c *combatTx) (any, error) {
		done, err = s.setMembersIn(ctx, c, zoneID, asked, seen)
		return done, err
	})
	if err != nil {
		return nil, s.dbError(ctx, "set who is in a spell zone", err)
	}
	out, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		read := res.released // who reads a creature the edit let go, and everyone when a player reads another list
		read.all = read.all || !done.Secret
		s.publishReaders(ctx, m.CampaignID, d, read)
		all, users := read.users(d.cs, nil) // the log is told as the combat is: there is no map, so no fog
		s.publishLogChanged(ctx, m.CampaignID, d.enc.ID, all)
		for _, u := range users {
			s.sayOf(ctx)(m.CampaignID, live.Event{Audience: live.Audience{UserID: u}, Message: combatLogChangedMessage(d.enc.ID, false)})
		}
	})
	if err != nil {
		return nil, err
	}
	if res.repeated {
		if done, err = readEvent(res.payload); err != nil {
			return nil, s.dbError(ctx, "read what the edit did", err)
		}
	}
	return connect.NewResponse(&playv1.SetSpellZoneMembersResponse{Encounter: out, Added: done.ZoneMembers.Answer()}), nil
}

// setMembersIn is the transaction of SetSpellZoneMembers. The event it returns is secret when no player reads a change.
func (s *Service) setMembersIn(ctx context.Context, c *combatTx, zoneID string, asked, seen zonedef.Members) (actionEvent, error) {
	z, cs, err := zoneToList(ctx, c, zoneID)
	if err != nil {
		return actionEvent{}, err
	}
	owner, _ := combatantByID(cs, z.row.OwnerID)
	after, err := z.editedList(cs, owner, asked, seen)
	if err != nil {
		return actionEvent{}, err
	}
	before, err := shootZoneMove(ctx, c, z)
	if err != nil {
		return actionEvent{}, err
	}
	was := z.members.Only(func(id string) bool { // one that left the combat is in no list the master reads
		_, ok := combatantByID(cs, id)
		return ok
	})
	ev := zoneEvent(z, c.enc.Round, !playersReadTheChange(cs, owner, was, after), "zone_members_set", "")
	ev.ZoneMembers = zonedef.EditOf(was, after)
	if ev.ZoneMembers.Brought, err = s.relist(ctx, c, z, after); err != nil {
		return actionEvent{}, err
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	ev.ZoneMove, err = before.changes(ctx, c)
	return ev, err
}

// zoneToList is the zone of a running combat without a map, and the combatants.
func zoneToList(ctx context.Context, c *combatTx, zoneID string) (*zone, []playdb.Combatant, error) {
	switch {
	case c.enc.Status != statusActive:
		return nil, nil, errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_NOT_ACTIVE, "the combat is not running")
	case !isTheatre(c.enc):
		return nil, nil, errTheatreOnly()
	}
	row, err := c.q.GetSpellZone(ctx, playdb.GetSpellZoneParams{ID: zoneID, EncounterID: c.enc.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, connect.NewError(connect.CodeNotFound, errors.New("zone not found"))
	}
	if err != nil {
		return nil, nil, fmt.Errorf("find the spell zone: %w", err)
	}
	z, ok := readZone(row)
	if !ok || z.members == nil {
		return nil, nil, connect.NewError(connect.CodeNotFound, errors.New("zone not found"))
	}
	cs, err := listCombatants(ctx, c)
	return z, cs, err
}

// editedList checks the master's list against the zone and returns the one to keep. `seen` is compared with the list as
// the master reads it: the creatures of the fight that stand. A defeated one, which that list does not show, stays where it is.
func (z *zone) editedList(cs []playdb.Combatant, owner playdb.Combatant, asked, seen zonedef.Members) (zonedef.Members, error) {
	asked = z.def.Grouped(asked)
	if !z.def.HasNear() && asked.AnyNear() {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("this area has no second group"))
	}
	inFight := func(id string) bool {
		_, ok := combatantByID(cs, id)
		return ok
	}
	changed := func(ids []string) error {
		return errEncounter(playv1.EncounterBlockedReason_ENCOUNTER_BLOCKED_REASON_ZONE_MEMBERS_CHANGED, "who is in the area changed",
			func(b *playv1.EncounterBlocked) { b.CombatantIds = ids })
	}
	if ids := asked.Unknown(inFight); len(ids) > 0 {
		return nil, changed(ids)
	}
	fallen := func(id string) bool {
		o, _ := combatantByID(cs, id)
		return o.Defeated
	}
	standing := z.members.Only(func(id string) bool { return inFight(id) && !fallen(id) })
	if !standing.Same(seen) {
		return nil, changed(nil)
	}
	after, err := z.resolved(cs, owner, asked)
	if err != nil {
		return nil, err
	}
	return append(after, z.members.Only(func(id string) bool { return fallen(id) && !asked.Has(id) })...), nil
}

// resolved is the asked list without the listed creatures the zone spares now; one it spares cannot be added.
func (z *zone) resolved(cs []playdb.Combatant, owner playdb.Combatant, asked zonedef.Members) (zonedef.Members, error) {
	after, ok := zonedef.Resolve(*z.members, asked, func(id string) bool {
		o, found := combatantByID(cs, id)
		return found && z.spares(owner, o)
	})
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the area spares a creature listed"))
	}
	return after, nil
}

// playersReadTheChange says a player reads another list after the change: the caster is seen, and so is a standing
// creature that came, went or changed group.
func playersReadTheChange(cs []playdb.Combatant, owner playdb.Combatant, before, after zonedef.Members) bool {
	return !owner.Hidden && slices.ContainsFunc(zonedef.Changed(before, after), func(id string) bool {
		o, ok := combatantByID(cs, id)
		return ok && !o.Hidden && !o.Defeated
	})
}

// relist writes the new list and catches who entered the area, on the turn that runs, saying what each creature put in a
// group it was not in was brought.
func (s *Service) relist(ctx context.Context, c *combatTx, z *zone, after zonedef.Members) ([]zonedef.Brought, error) {
	entered, nowNear, _ := zonedef.Diff(*z.members, after)
	if err := z.setMembers(ctx, c, after); err != nil {
		return nil, err
	}
	mark := currentMark(c)
	var out []zonedef.Brought
	for i, id := range entered {
		if gone, err := z.goneAfter(ctx, c, i); err != nil || gone {
			return out, err
		}
		already := z.def.OnEnter && z.hitOn(id, mark)
		if err := s.catchByID(ctx, c, zoneCatch{z: z, why: zoneWhyEnter, mark: mark, round: c.enc.Round}, id); err != nil {
			return nil, err
		}
		outcome := zonedef.Outcome(already, z.hitOn(id, mark), z.asksNoSave(zoneWhyEnter))
		out = append(out, zonedef.Brought{ID: id, Outcome: int32(outcome)})
	}
	for _, id := range nowNear { // the second group asks nothing on the way in
		out = append(out, zonedef.Brought{ID: id, Outcome: int32(zonedef.Outcome(false, false, false))})
	}
	return out, nil
}

// setMembers writes who is in a zone of a combat without a map.
func (z *zone) setMembers(ctx context.Context, c *combatTx, m zonedef.Members) error {
	z.members, z.row.Members = &m, m.JSON()
	if err := c.q.SetSpellZoneMembers(ctx, playdb.SetSpellZoneMembersParams{ID: z.row.ID, Members: z.row.Members}); err != nil {
		return fmt.Errorf("set who is in the spell zone: %w", err)
	}
	return nil
}

// zoneMembersLine is the line of the master's edit of who is in an area: his alone.
func zoneMembersLine(b *logBuilder, e playdb.ListEncounterEventsRow, entry *logEntry) bool {
	entry.masterOnly = true
	return effectLine(b, e, entry)
}
