package play

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"connectrpc.com/connect"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/beside"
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

// besideOf is who stands beside whom now: the pairs of opposite sides still in the combat and not defeated.
func besideOf(ctx context.Context, q *playdb.Queries, enc playdb.Encounter, cs []playdb.Combatant) (beside.State, error) {
	stored, err := besideStored(ctx, q, enc)
	if err != nil || len(stored) == 0 {
		return nil, err
	}
	return stored.Among(beside.Sides(fightersOf(cs))), nil
}

func fightersOf(cs []playdb.Combatant) []beside.Fighter {
	out := make([]beside.Fighter, len(cs))
	for i, c := range cs {
		out[i] = beside.Fighter{ID: c.ID, Side: c.Side, Defeated: c.Defeated}
	}
	return out
}

// besideAfterMelee is what an attack from within 5 ft says, hit or miss: the attacker stands beside each
// target of the other side. Nil on a map, for an attack that is not such a one, and for a target of its side.
func besideAfterMelee(ctx context.Context, c *combatTx, shape attackShape, attacker playdb.Combatant, targets ...playdb.Combatant) (*beside.Fact, error) {
	near := shape.Melee && shape.MeleeReachFt <= meleeReachFt && (shape.Thrown || shape.RangeFt <= meleeReachFt)
	if !near || !isTheatre(c.enc) {
		return nil, nil
	}
	stored, err := c.storedBeside(ctx)
	if err != nil {
		return nil, err
	}
	var other []string
	for _, t := range targets {
		if t.Side != attacker.Side {
			other = append(other, t.ID)
		}
	}
	return stored.Melee(attacker.ID, other), nil
}

// besideLeft is what a creature that goes away from where it stood says: it is beside nobody. Nil on a
// map and for one that was beside nobody.
func besideLeft(ctx context.Context, c *combatTx, who string) (*beside.Fact, error) {
	stored, err := c.storedBeside(ctx)
	return stored.Leaves(who), err
}

// leftBeside are the combatants the mover was beside, among those the caller reads (RN-10).
func leftBeside(f *beside.Fact, mover string, read []*playv1.Combatant) []string {
	fighters := make([]beside.Fighter, len(read))
	for i, c := range read {
		fighters[i] = beside.Fighter{ID: c.GetId(), Side: c.GetSide().String(), Defeated: c.GetDefeated()}
	}
	return f.Left(mover, fighters)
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
// cannot move them: a change of one reads nothing to say who fell. An action held for a reaction and
// replayed inside one reads its own (writeAmbient).
var hpUntouched = []string{
	eventCoverSet, eventSideSet, eventSunlightSet, eventSurpriseSet, eventMonsterReactionSet, eventMountKindSet,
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
	for id, was := range c.standing {
		if hp, ok := now[id]; ok && was.HP > 0 && hp.HP == 0 {
			fell = append(fell, id)
		}
	}
	if len(fell) == 0 {
		return payload, nil, nil
	}
	slices.Sort(fell)
	ev, ok := payload.(actionEvent)
	if !ok || !slices.Contains(besideKinds, kind) {
		return payload, fell, sayFell(ctx, c, fell)
	}
	f := beside.Fact{}
	if ev.Beside != nil {
		f = *ev.Beside
	}
	f.Fell, ev.Beside = fell, &f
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
	run.players = playersWhoSee(target, changed, cs)
	return f, nil
}

// playersWhoSee are the players whose own creature is in one of the changed pairs with one they see.
func playersWhoSee(target playdb.Combatant, changed []string, cs []playdb.Combatant) []string {
	var out []string
	for _, o := range cs {
		if !slices.Contains(changed, o.ID) {
			continue
		}
		for _, end := range [][2]playdb.Combatant{{target, o}, {o, target}} {
			if end[0].UserID != nil && !end[1].Hidden && !slices.Contains(out, *end[0].UserID) {
				out = append(out, *end[0].UserID)
			}
		}
	}
	return out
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
