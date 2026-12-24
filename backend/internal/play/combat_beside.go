package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
	"github.com/PuraFome/meuRPG/backend/internal/play/distance"
	"github.com/PuraFome/meuRPG/backend/internal/play/landing"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Who stands beside whom in a combat without a map (RN-25). Nothing keeps it but the events of the
// combat: each says what it put on or took off (actionEvent.Beside), and play/beside adds them up,
// leaving out what an undo took back.

// besideKinds are the kinds of event that can say something of it: the actions an undo takes back
// and the master's list.
var besideKinds = append(slices.Clone(undoableKinds), eventBesideSet)

// besideStored is what the combat's events add up to; nothing on a map.
func besideStored(ctx context.Context, q *playdb.Queries, enc playdb.Encounter) (beside.State, error) {
	if !isTheatre(enc) {
		return nil, nil
	}
	rows, err := q.ListBesideEvents(ctx, playdb.ListBesideEventsParams{EncounterID: &enc.ID, Kinds: besideKinds})
	if err != nil {
		return nil, fmt.Errorf("list who stands beside whom: %w", err)
	}
	events := make([]beside.Event, len(rows))
	for i, r := range rows {
		events[i] = beside.Event{ID: r.ID, Kind: r.Kind, Fact: r.Beside, Undone: r.Undone, UndoneAlso: r.UndoneAlso}
	}
	return beside.Fold(events)
}

// storedBeside is besideStored for a change: read once, and again only after the change wrote an event.
func (c *combatTx) storedBeside(ctx context.Context) (beside.State, error) {
	if c.besideRead == nil {
		stored, err := besideStored(ctx, c.q, c.enc)
		if err != nil {
			return nil, err
		}
		c.besideRead = &stored
	}
	return *c.besideRead, nil
}

func fightersOf(cs []playdb.Combatant) []beside.Fighter {
	out := make([]beside.Fighter, len(cs))
	for i, c := range cs {
		out[i] = beside.Fighter{ID: c.ID, Side: c.Side, Defeated: c.Defeated, Hidden: c.Hidden, User: conv.OrZero(c.UserID)}
	}
	return out
}

// besideAfterAttack is what an attack says by the distance it was taken at, hit or miss, of the targets of the
// other side (distance.Marks). Nil on a map, where no distance is taken.
func besideAfterAttack(ctx context.Context, c *combatTx, attacker playdb.Combatant, aims map[string]distance.Aim, targets ...playdb.Combatant) (*beside.Fact, error) {
	if !isTheatre(c.enc) {
		return nil, nil
	}
	stored, err := c.storedBeside(ctx)
	if err != nil {
		return nil, err
	}
	var other []distance.Target
	for _, t := range targets {
		if t.Side != attacker.Side {
			other = append(other, distance.Target{ID: t.ID, Aim: aims[t.ID]})
		}
	}
	return distance.Marks(stored, attacker.ID, other), nil
}

// besideLeft is what a creature that goes away from where it stood says: it is beside nobody. Nil on a
// map and for one that was beside nobody.
func besideLeft(ctx context.Context, c *combatTx, who string) (*beside.Fact, error) {
	stored, err := c.storedBeside(ctx)
	return stored.Leaves(who), err
}

// besideAfterSpend is who the spent movement left: nobody after a high jump, which comes down where it left.
func besideAfterSpend(ctx context.Context, c *combatTx, who, jump string) (*beside.Fact, error) {
	if jump == jumpHigh {
		return nil, nil
	}
	return besideLeft(ctx, c, who)
}

// besideView puts on a combatant who stands beside it: every one for the master, with what an attack or a
// cast put there this turn; for a player, those they see beside a creature they play (RN-10).
func (d *encounterData) besideView(p *playv1.Combatant, c playdb.Combatant, v combatViewer) {
	if !v.readsBesideOfAll() && !v.owns(c) {
		return
	}
	for _, o := range d.cs {
		if !d.beside.Has(c.ID, o.ID) || !v.sees(o) {
			continue
		}
		p.BesideIds = append(p.BesideIds, o.ID)
		if v.readsBesideOfAll() && d.beside.New(c.ID, o.ID) {
			p.BesideNewIds = append(p.BesideNewIds, o.ID)
		}
	}
}

// hpUntouched are the kinds, beside the undoable ones that keep no hit points (leavesHPAlone), that
// move none by themselves: nothing is read before a change of one. What it sets off reads its own: a
// turn it passes (startTurn) and an action held for a reaction that it replays (writeAmbient).
var hpUntouched = []string{
	eventCoverSet, eventSideSet, eventSunlightSet, eventSurpriseSet, eventMonsterReactionSet, eventMountKindSet, eventConcentrationNameSet,
	eventInitiativeSubmitted, eventInitiativeOrderSet, eventCombatantHiddenSet, eventCombatantsAdded, eventCombatantRemoved,
	eventEncounterStarted, eventEncounterEnded, eventRollModeRequested, eventRollModeAnswered, eventOpportunityOffered,
}

// standingOf keeps the hit points before a change to a combat without a map, so that who falls in it
// is said (keepFallen). before are the ones the change already read for its undo, nil for none.
func (s *Service) standingOf(ctx context.Context, c *combatTx, kind string, before map[string]hpState) (err error) {
	c.standing = nil
	if !isTheatre(c.enc) || slices.Contains(leavesHPAlone, kind) || slices.Contains(hpUntouched, kind) {
		return nil
	}
	if c.standing = before; before == nil {
		c.standing, _, err = s.hpSnapshot(ctx, c)
	}
	return err
}

// keepFallen says in the change's event who dropped to 0 hit points in it: every pair of theirs goes. An
// event whose kind cannot say it (nothing takes it back) is left as it is, and a beside_set says it.
// fell are the ones it said.
func (s *Service) keepFallen(ctx context.Context, c *combatTx, kind string, payload any) (said any, fell []string, err error) {
	if len(c.standing) == 0 {
		return payload, nil, nil
	}
	now := c.hpAfter // what withHolds read for the event's undo
	if now == nil {
		if now, _, err = s.hpSnapshot(ctx, c); err != nil {
			return nil, nil, err
		}
	}
	fell = beside.Fallen(c.standing, now, func(h hpState) int32 { return h.HP })
	if len(fell) == 0 {
		return payload, nil, nil
	}
	ev, ok := payload.(actionEvent)
	if !ok || !slices.Contains(besideKinds, kind) {
		return payload, fell, sayFell(ctx, c, fell)
	}
	ev.Beside = ev.Beside.WithFell(fell)
	return ev, fell, nil
}

// saidBeside is an event that only says who stands beside whom: the master's alone to read.
func (c *combatTx) saidBeside(f *beside.Fact) actionEvent {
	return actionEvent{Round: c.enc.Round, Secret: true, Beside: f}
}

// sayFell writes a fall that the event of its change cannot say.
func sayFell(ctx context.Context, c *combatTx, fell []string) error {
	return insertEvent(ctx, c, eventBesideSet, &c.actorUserID, nil, c.saidBeside(&beside.Fact{Fell: fell}))
}

// sayCharacterFell is sayFell for a character whose hit points were written outside a change to the combat
// (the master's correction, a trap's damage): a combat without a map it is in hears that it fell.
func sayCharacterFell(ctx context.Context, c *combatTx, change vitalsChange) error {
	if !isTheatre(c.enc) || change.before.GetHitPointsCurrent() == 0 || change.after.GetHitPointsCurrent() > 0 {
		return nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return err
	}
	var fell []string
	for _, who := range cs {
		if who.Kind == kindPlayer && who.CharacterID == change.characterID {
			fell = append(fell, who.ID)
		}
	}
	return sayFell(ctx, c, fell)
}

// besideRun is what the master's list leaves to tell: the players whose view of it changed.
type besideRun struct {
	cover   bool
	players []string
}

// besideListFact checks the master's list of who stands beside a combatant and says what it puts on and
// takes off: nil when the list is the one already there. run takes the players to tell.
func (s *Service) besideListFact(ctx context.Context, c *combatTx, call masterTargetCall, target playdb.Combatant, ids []string, run *besideRun) (*beside.Fact, error) {
	if !isTheatre(c.enc) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("set_beside is for a combat without a map"))
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	if target.Defeated {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("beside_ids is for a combatant that is not defeated"))
	}
	var listed []string
	for _, raw := range ids {
		id, err := parseCombatID(raw, "combatant")
		if err != nil {
			return nil, err
		}
		o, err := findCombatant(cs, id, viewerOf(call.m))
		if err != nil {
			return nil, err
		}
		if o.ID == target.ID || o.Side == target.Side || o.Defeated || slices.Contains(listed, o.ID) {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("beside_ids takes each combatant of the other side once, none of them defeated"))
		}
		listed = append(listed, o.ID)
	}
	stored, err := c.storedBeside(ctx)
	if err != nil {
		return nil, err
	}
	now := stored.Among(beside.Sides(fightersOf(cs)))
	f, changed := now.Listed(target.ID, target.Side, listed, fightersOf(cs))
	run.players = beside.Watchers(target.ID, changed, fightersOf(cs))
	return f, nil
}

// publishBeside tells who hears of the master's list: the master, and the players whose view changed to
// read the combat again, with nothing that names what changed. With the cover changed too, as a cover.
func (s *Service) publishBeside(campaignID, combatantID string, run *besideRun) func(context.Context, *encounterData) {
	return func(ctx context.Context, d *encounterData) {
		if run.cover {
			s.publishEncounterChangedFor(ctx, campaignID, d, combatantID)
			return
		}
		s.publishEncounterChangedToMaster(ctx, campaignID, d.enc)
		blind := encounterChangedMessage(playdb.Encounter{ID: d.enc.ID, Mode: d.enc.Mode})
		for _, user := range run.players {
			s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{UserID: user, NotMaster: true}, Message: blind})
		}
	}
}

// sealBeside says what the cast that happened changes of who stands beside whom in a combat without a map: a teleport
// takes the caster away from everybody, and a touch spell attack puts it beside its targets.
func (f *castFlow) sealBeside(ctx context.Context) (err error) {
	if _, teleports := landing.ReachFt[f.call.spellKey]; teleports {
		f.out.made.Beside, err = besideLeft(ctx, f.c, f.caster.ID)
		return err
	}
	if f.sp.AttackType != "" {
		f.out.made.Beside, err = besideAfterAttack(ctx, f.c, f.caster, f.out.modes.aims, f.targs...)
	}
	return err
}

// coverIn is the change of SetCombatantCover: the master's cover mark on a combatant and, with set_beside, his list of
// who stands beside it in a combat without a map. Each of the two that changes writes its own event.
func (s *Service) coverIn(ctx context.Context, c *combatTx, call masterTargetCall, mark string, req *playv1.SetCombatantCoverRequest, run *besideRun) (any, error) {
	if err := notEnded(c.enc); err != nil {
		return nil, err
	}
	target, err := s.masterTargetOf(ctx, c, call)
	if err != nil {
		return nil, err
	}
	var fact *beside.Fact
	run.cover = true
	if req.GetSetBeside() {
		if fact, err = s.besideListFact(ctx, c, call, target, req.GetBesideIds(), run); err != nil {
			return nil, err
		}
		if run.cover = mark != target.CoverMark; !run.cover && fact == nil {
			return nil, nil
		}
	}
	if err := c.q.SetCombatantCoverMark(ctx, playdb.SetCombatantCoverMarkParams{ID: target.ID, CoverMark: mark}); err != nil {
		return nil, fmt.Errorf("set the cover: %w", err)
	}
	if err := touch(ctx, c); err != nil {
		return nil, err
	}
	c.characterID = &target.CharacterID
	list := actionEvent{Round: c.enc.Round, Secret: true, Actor: target.ID, Beside: fact}
	if !run.cover {
		c.kind = eventBesideSet
		return list, nil
	}
	if fact != nil {
		if err := insertEvent(ctx, c, eventBesideSet, &call.m.UserID, nil, list); err != nil {
			return nil, err
		}
	}
	return actionEvent{Round: c.enc.Round, Secret: target.Hidden, Actor: target.ID, CoverMark: mark, CoverMarkBefore: target.CoverMark}, nil
}
