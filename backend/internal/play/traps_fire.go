package play

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"uuid"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/platform/logging"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The master firing a trap (MR-035, D5; a token landing in one is in traps_dropped.go): in a
// combat that runs on the trap's map the firing is a combat change (combat_traps.go);
// otherwise traps_fire_outside.go writes it, with the damage to a player's character waiting for
// the master in trap_damages. NPCs outside a combat have no hit points stored, so
// what a trap does to one is only a line of the history.

// maxTrapTargets is how many creatures one firing may catch.
const maxTrapTargets = 40

// fireRequest is a FireTrap request that passed the checks that need no read: the key, the
// trap's map and point (normalized), the creatures picked (nil for the creatures in the area)
// and the firing it adds them to, if any.
type fireRequest struct {
	key     string
	mapID   string
	pointID string
	targets []string
	extend  string
}

// errFiringNotFound is the answer for a firing to extend that is not there.
func errFiringNotFound() error {
	return connect.NewError(connect.CodeNotFound, errors.New("firing not found"))
}

// parseFireRequest reads and checks what a FireTrap request says on its own.
func parseFireRequest(msg *playv1.FireTrapRequest) (fireRequest, error) {
	key, err := parseKey(msg.GetIdempotencyKey())
	if err != nil {
		return fireRequest{}, err
	}
	mapID, err := uuid.Parse(msg.GetMapId())
	if err != nil {
		return fireRequest{}, errTrapNotFound()
	}
	pointID, err := uuid.Parse(msg.GetPointId())
	if err != nil {
		return fireRequest{}, errTrapNotFound()
	}
	targets, err := parseFireTargets(msg.GetTargetIds())
	if err != nil {
		return fireRequest{}, err
	}
	extend := msg.GetExtendFiringId()
	if err := checkFireExtend(extend, targets); err != nil {
		return fireRequest{}, err
	}
	return fireRequest{key: key, mapID: mapID.String(), pointID: pointID.String(), targets: targets, extend: extend}, nil
}

// parseFireTargets checks the creatures the master picks: none means the creatures in the area.
func parseFireTargets(ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil // the creatures in the area
	}
	if len(ids) > maxTrapTargets {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("target_ids must have at most %d ids", maxTrapTargets))
	}
	for _, id := range ids {
		if _, err := uuid.Parse(id); err != nil {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("target_ids must be UUIDs"))
		}
	}
	return ids, nil
}

// checkFireExtend checks the firing to extend: it needs the creatures to add.
func checkFireExtend(extend string, targets []string) error {
	if extend == "" {
		return nil
	}
	if _, err := uuid.Parse(extend); err != nil {
		return errFiringNotFound()
	}
	if len(targets) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("extend_firing_id needs the target_ids to add"))
	}
	return nil
}

// FireTrap implements playv1connect.PlayServiceHandler.
func (s *Service) FireTrap(
	ctx context.Context,
	req *connect.Request[playv1.FireTrapRequest],
) (*connect.Response[playv1.FireTrapResponse], error) {
	m, err := authz.RequireCampaignRole(ctx, req.Msg.GetCampaignId(), authz.RoleMaster)
	if err != nil {
		return nil, err
	}
	fr, err := parseFireRequest(req.Msg)
	if err != nil {
		return nil, err
	}
	trap, err := s.trapToFire(ctx, m.CampaignID, fr)
	if err != nil {
		return nil, err
	}
	session, err := s.openSession(ctx, m.CampaignID)
	if err != nil {
		return nil, err
	}
	if err := s.refuseFiringWithoutAMap(ctx, session.ID, fr.key); err != nil {
		return nil, err
	}
	enc, inCombat, err := s.runningEncounterOn(ctx, session.ID, trap.MapID)
	if err != nil {
		return nil, s.dbError(ctx, "find the combat", err)
	}
	if fr.extend != "" {
		if err := s.checkFiringExtendable(ctx, session.ID, fr, trap, enc, inCombat); err != nil {
			return nil, err
		}
	}
	if inCombat {
		return s.fireByHandInCombat(ctx, m, fr.key, trap, enc, fr.targets, fr.extend)
	}
	return s.fireByHandOutsideCombat(ctx, m, session.ID, fr, trap)
}

// trapToFire reads the trap the request names off its map.
func (s *Service) trapToFire(ctx context.Context, campaignID string, fr fireRequest) (maplink.Trap, error) {
	if s.traps == nil {
		return maplink.Trap{}, errNoTraps()
	}
	traps, err := s.traps.Traps(ctx, nil, campaignID, fr.mapID)
	if err != nil {
		return maplink.Trap{}, s.dbError(ctx, "read the map's traps", err)
	}
	i := slices.IndexFunc(traps, func(t maplink.Trap) bool { return t.PointID == fr.pointID })
	if i < 0 {
		return maplink.Trap{}, errTrapNotFound()
	}
	return traps[i], nil
}

// refuseFiringWithoutAMap refuses a firing while a combat with no map runs: it has no traps
// (RN-25). A retry of a firing made before it began (the key is already in the history) still
// gets its stored answer.
func (s *Service) refuseFiringWithoutAMap(ctx context.Context, sessionID, key string) error {
	theatre, err := theatreRunning(ctx, s.queries, sessionID)
	if err != nil {
		return s.dbError(ctx, "find the combat", err)
	}
	if !theatre {
		return nil
	}
	seen, err := keySeen(ctx, s.queries, sessionID, key)
	if err != nil {
		return s.dbError(ctx, "find the event of this idempotency key", err)
	}
	if !seen {
		return errNeedsAMap()
	}
	return nil
}

// checkFiringExtendable checks the firing to extend: it is this trap's, from this session, in the
// same place (a combat, or outside one), made once and not itself an extension, and the trap is
// as it left it.
func (s *Service) checkFiringExtendable(ctx context.Context, sessionID string, fr fireRequest, trap maplink.Trap, enc playdb.Encounter, inCombat bool) error {
	host, hostEncounter, err := s.firingToExtend(ctx, sessionID, fr.extend, trap.PointID)
	if err != nil {
		return err
	}
	if host.ExtendsID != "" || trap.State != "triggered" || !firedWhere(hostEncounter, enc, inCombat) {
		return connect.NewError(connect.CodeInvalidArgument, errors.New("that firing cannot be extended now"))
	}
	return nil
}

// firingToExtend reads the event of the firing to extend: the firing and the combat it was made in
// (nil for outside one). An event that is not a firing of the trap is not found.
func (s *Service) firingToExtend(ctx context.Context, sessionID, extend, pointID string) (*trapFireEvent, *string, error) {
	row, err := s.queries.GetSessionEventByID(ctx, playdb.GetSessionEventByIDParams{GameSessionID: sessionID, ID: extend})
	var host actionEvent
	if err == nil {
		err = json.Unmarshal(row.Payload, &host)
	}
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.Kind != eventTrapTriggered || host.Trap == nil || host.Trap.PointID != pointID)) {
		return nil, nil, errFiringNotFound()
	}
	if err != nil {
		return nil, nil, s.dbError(ctx, "read the firing", err)
	}
	return host.Trap, row.EncounterID, nil
}

// firedWhere says the firing was made where the new one is: in the running combat, or outside one.
func firedWhere(hostEncounter *string, enc playdb.Encounter, inCombat bool) bool {
	if inCombat {
		return hostEncounter != nil && *hostEncounter == enc.ID
	}
	return hostEncounter == nil
}

// fireByHandOutsideCombat is FireTrap while no combat runs on the trap's map.
func (s *Service) fireByHandOutsideCombat(ctx context.Context, m authz.Membership, sessionID string, fr fireRequest, trap maplink.Trap) (*connect.Response[playv1.FireTrapResponse], error) {
	fired, firingID, repeated, err := s.fireOutsideCombat(ctx, m.CampaignID, m.UserID, fr.key, fireHash(trap, fr.extend, fr.targets), trap, fr.targets, nil, true, fr.extend)
	if err != nil {
		return nil, s.dbError(ctx, "fire a trap", err)
	}
	if !repeated {
		s.logFiring(ctx, fired, false) // the streams were told in the transaction
	} else if fired, err = s.firingWithParts(ctx, sessionID, firingID, fired); err != nil {
		return nil, s.dbError(ctx, "read the firing", err) // the answer of the first call listed every creature, whatever the events it took
	}
	names, err := s.characterLabels(ctx, m.CampaignID, fired)
	if err != nil {
		return nil, s.dbError(ctx, "read the characters' names", err)
	}
	if fr.extend != "" {
		firingID = fr.extend
	}
	return connect.NewResponse(&playv1.FireTrapResponse{Firing: firingProto(fired, firingID, trap.Name, trapView{master: true, names: s.namesFor(ctx, m.CampaignID), label: func(id string) string { return names[id] }})}), nil
}

// fireHash is the request hash of a trap fired by hand: the trap, the firing it extends and
// who it hits, in any order.
func fireHash(trap maplink.Trap, extend string, targetIDs []string) *string {
	return requestHash(append([]string{trap.PointID, extend}, slices.Sorted(slices.Values(targetIDs))...)...)
}

// fireByHandInCombat is FireTrap while a combat runs on the trap's map.
func (s *Service) fireByHandInCombat(ctx context.Context, m authz.Membership, key string, trap maplink.Trap, enc playdb.Encounter, targetIDs []string, extend string) (*connect.Response[playv1.FireTrapResponse], error) {
	var made actionEvent
	res, err := s.write(ctx, combatWrite{m: m, key: key, hash: fireHash(trap, extend, targetIDs), kind: eventTrapTriggered, encounterID: enc.ID}, func(c *combatTx) (any, error) {
		ev, err := s.fireByHandChange(ctx, c, trap, targetIDs, extend)
		if err != nil {
			return nil, err
		}
		made = ev
		return made, nil
	})
	if err != nil {
		return nil, s.dbError(ctx, "fire a trap", err)
	}
	ev, err := resultEvent(res, made)
	if err != nil {
		return nil, s.dbError(ctx, "read the firing", err)
	}
	if _, err := s.finish(ctx, m, res, func(ctx context.Context, d *encounterData) {
		s.afterFiring(ctx, m.CampaignID, ev.Trap, d.enc)
	}); err != nil {
		return nil, err
	}
	firingID, fired, err := s.firingInCombatAnswer(ctx, res, key, extend, ev.Trap)
	if err != nil {
		return nil, err
	}
	label := s.membersOf(ctx, res)
	return connect.NewResponse(&playv1.FireTrapResponse{Firing: firingProto(fired, firingID, trap.Name, trapView{master: true, names: s.namesFor(ctx, res.session.CampaignID), label: func(id string) string {
		c, _ := label(id)
		return c.Label
	}})}), nil
}

// fireByHandChange is the change a firing by hand makes in a combat: the creatures it catches
// are rolled and the combat is touched.
func (s *Service) fireByHandChange(ctx context.Context, c *combatTx, trap maplink.Trap, targetIDs []string, extend string) (actionEvent, error) {
	if err := notEnded(c.enc); err != nil {
		return actionEvent{}, err
	}
	caught, err := s.caughtByHand(ctx, c, trap, targetIDs)
	if err != nil {
		return actionEvent{}, err
	}
	fired, err := s.fireInCombat(ctx, c, trap, caught, true, extend)
	if errors.Is(err, maplink.ErrTrapNotArmed) {
		return actionEvent{}, errTrapNotArmed()
	}
	if err != nil {
		return actionEvent{}, err
	}
	if err := touch(ctx, c); err != nil {
		return actionEvent{}, err
	}
	return actionEvent{Round: c.enc.Round, Trap: fired}, nil
}

// caughtByHand are the combatants the master picked, or, with none picked, the ones in the area.
func (s *Service) caughtByHand(ctx context.Context, c *combatTx, trap maplink.Trap, targetIDs []string) ([]playdb.Combatant, error) {
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	var caught []playdb.Combatant
	if len(targetIDs) == 0 {
		caught = inArea(cs, trap)
	}
	for _, id := range targetIDs {
		who, err := findCombatant(cs, id, combatViewer{master: true})
		if err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(caught, func(o playdb.Combatant) bool { return o.ID == who.ID }) {
			caught = append(caught, who)
		}
	}
	return caught, nil
}

// firingInCombatAnswer is the id of the firing a firing by hand in a combat answers with, and the
// firing: the one it extends, or the event written under the key. A retry answers with every
// creature the first call caught, whatever the events it took.
func (s *Service) firingInCombatAnswer(ctx context.Context, res combatResult, key, extend string, fired *trapFireEvent) (string, *trapFireEvent, error) {
	if extend != "" {
		return extend, fired, nil
	}
	row, err := s.queries.GetSessionEventByIdempotencyKey(ctx, playdb.GetSessionEventByIdempotencyKeyParams{GameSessionID: res.session.ID, IdempotencyKey: &key})
	if err != nil {
		return "", nil, s.dbError(ctx, "read the firing", err)
	}
	if res.repeated {
		if fired, err = s.firingWithParts(ctx, res.session.ID, row.ID, fired); err != nil {
			return "", nil, s.dbError(ctx, "read the firing", err)
		}
	}
	return row.ID, fired, nil
}

// firingWithParts adds to a firing, as its event holds it, the creatures of the
// events written after it for the ones that did not fit (trapFireEvent.Part).
func (s *Service) firingWithParts(ctx context.Context, sessionID, hostID string, fired *trapFireEvent) (*trapFireEvent, error) {
	if fired == nil {
		return nil, nil
	}
	recent, err := s.queries.ListRecentSessionEvents(ctx, playdb.ListRecentSessionEventsParams{GameSessionID: sessionID, Limit: recentEvents})
	if err != nil {
		return nil, fmt.Errorf("read the latest events: %w", err)
	}
	group := fired.ExtendsID
	if group == "" {
		group = hostID
	}
	whole := *fired
	whole.Caught = slices.Clone(fired.Caught)
	at := slices.IndexFunc(recent, func(e playdb.ListRecentSessionEventsRow) bool { return e.ID == hostID })
	for i := at - 1; i >= 0; i-- { // the events after it, oldest first: its parts follow it back to back
		if recent[i].Kind != eventTrapTriggered {
			break
		}
		ev, err := readEvent(recent[i].Payload)
		if err != nil {
			return nil, fmt.Errorf("read the event of a part: %w", err)
		}
		if ev.Trap == nil || !ev.Trap.Part || ev.Trap.ExtendsID != group {
			break
		}
		whole.Caught = append(whole.Caught, ev.Trap.Caught...)
	}
	return &whole, nil
}

// logFiring logs a firing that was just made.
func (s *Service) logFiring(ctx context.Context, fired *trapFireEvent, inCombat bool) {
	if fired == nil {
		return
	}
	logging.Event(ctx, s.logger, "trap.triggered", slog.String("map_id", fired.MapID), slog.String("point_id", fired.PointID),
		slog.Int("caught", len(fired.Caught)), slog.Bool("in_combat", inCombat))
}

// tellFiredOutside collects what a firing outside a combat changed, for the streams once it is committed: the trap is public now
// (the maps module tells whoever sees the map), and the master's trap card has new damage to apply. The firing wrote an event, so
// the session's number moves. Nothing here names who the firing caught: a creature only the master hears of changes nothing a
// player is told.
func (s *Service) tellFiredOutside(h *hints, campaignID string, fired *trapFireEvent) {
	h.touch()
	if fired == nil {
		return
	}
	h.after(func(ctx context.Context, _ sayFn) {
		s.traps.TrapChanged(ctx, campaignID, fired.MapID, fired.PointID)
	})
	h.tell(campaignID, masterMapChanged(fired.MapID))
}

// afterFiring tells the streams, after the commit, what a firing in a combat, or one a puzzle's wrong answer made, changed: the trap
// is public now (everyone who sees the map), the combat and its log changed, and
// the master's trap card has new damage to apply.
func (s *Service) afterFiring(ctx context.Context, campaignID string, fired *trapFireEvent, enc playdb.Encounter) {
	s.sayFiring(ctx, s.sayNow, campaignID, fired, enc)
}

// sayFiring is afterFiring through say: an after-commit step of Service.tx tells it with the session's number.
func (s *Service) sayFiring(ctx context.Context, say sayFn, campaignID string, fired *trapFireEvent, enc playdb.Encounter) {
	if fired == nil {
		return
	}
	s.logFiring(ctx, fired, enc.ID != "")
	s.sayFiringHints(ctx, say, campaignID, fired, enc)
}

// sayFiringHints is sayFiring without the log line: the hints of a firing, told again for a retry.
func (s *Service) sayFiringHints(ctx context.Context, say sayFn, campaignID string, fired *trapFireEvent, enc playdb.Encounter) {
	s.traps.TrapChanged(ctx, campaignID, fired.MapID, fired.PointID)
	switch {
	case enc.ID == "":
	case fired.addsNothingForAnyPlayer(): // creatures only the master is given: the players cannot count his additions to a firing
		say(campaignID, live.Event{Audience: live.Audience{Master: true}, Message: encounterChangedMessage(enc)})
		s.sayLogChange(ctx, say, campaignID, enc.ID, false, false)
	default:
		s.tellEncounterChanged(ctx, say, campaignID, enc)
		s.sayLogChange(ctx, say, campaignID, enc.ID, true, false)
	}
	say(campaignID, live.Event{Audience: live.Audience{Master: true}, Message: mapChangedHint(fired.MapID)}) // the master's trap card: damage waits there
}

// characterLabels returns the names of the characters a firing caught.
func (s *Service) characterLabels(ctx context.Context, campaignID string, fired *trapFireEvent) (map[string]string, error) {
	var ids []string
	for _, cc := range fired.Caught {
		ids = append(ids, cc.Target)
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	named, err := s.creatureLabels(ctx, campaignID, fired.Caught)
	if err != nil {
		return nil, err
	}
	chars, err := s.roster.SessionCharacters(ctx, nil, campaignID, ids)
	if err != nil {
		return nil, err
	}
	for _, c := range chars {
		out[c.ID] = c.Name
	}
	maps.Copy(out, named)
	return out, nil
}
