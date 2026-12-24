package play

import (
	"context"
	"fmt"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// The messages of the combat's live events, built in one place so that the master's,
// the players' and the fog's copies say the same thing.

func encounterChangedMessage(e playdb.Encounter) *playv1.WatchGameSessionResponse {
	return &playv1.WatchGameSessionResponse{Event: &playv1.WatchGameSessionResponse_EncounterChanged_{
		EncounterChanged: &playv1.WatchGameSessionResponse_EncounterChanged{EncounterId: e.ID, Revision: e.Revision, Mode: modeProto(e.Mode)},
	}}
}

// turnChangedMessage carries the combat's revision for the master, whose screen holds
// the same number. A player's read counts what they can see (a different scale), so
// their copy says 0, "no number to compare".
func turnChangedMessage(e playdb.Encounter, turn turnView, revision int32) *playv1.WatchGameSessionResponse {
	return &playv1.WatchGameSessionResponse{Event: &playv1.WatchGameSessionResponse_TurnChanged_{
		TurnChanged: &playv1.WatchGameSessionResponse_TurnChanged{
			EncounterId: e.ID, Round: e.Round, CurrentCombatantId: turn.currentID, MasterTurn: turn.masterTurn, Revision: revision,
		},
	}}
}

func combatantMovedMessage(e playdb.Encounter, c playdb.Combatant) *playv1.WatchGameSessionResponse {
	return &playv1.WatchGameSessionResponse{Event: &playv1.WatchGameSessionResponse_CombatantMoved_{
		CombatantMoved: &playv1.WatchGameSessionResponse_CombatantMoved{
			EncounterId: e.ID, CombatantId: c.ID, Col: *c.GridCol, Row: *c.GridRow,
		},
	}}
}

// publishTurnChangedToPlayers tells the players who is on turn. Without the fog it is
// one event for all of them; with it, each player gets the turn as they see it (an
// NPC they do not see is "Vez do mestre"). When what they see cannot be read they
// are told nothing here, and read the combat again on the encounter_changed that
// every change of the turn also publishes.
func (s *Service) publishTurnChangedToPlayers(ctx context.Context, campaignID string, d *encounterData) {
	f, err := s.fogSightOf(ctx, campaignID, d.enc)
	switch {
	case err != nil:
		s.logger.ErrorContext(ctx, "play: cannot work out what the players see in a combat", "error", err)
	case f == nil:
		s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{Players: true}, Message: turnChangedMessage(d.enc, d.turnFor(combatViewer{}), 0)})
	default:
		for _, u := range f.sight.Users() {
			turn := d.turnFor(combatViewer{userID: u, unseen: f.unseenFor(u, d.cs)})
			s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{UserID: u}, Message: turnChangedMessage(d.enc, turn, 0)})
		}
	}
}

// publishMovedToPlayers tells the players that a combatant moved. A player's
// character or creature, and any combatant on a map without the fog, go to every
// player; an NPC of a fog map goes only to the players who see its new
// square. A player who saw the square it left (in the sight read before the change)
// and not the new one gets the content-free encounter_changed, to read the combat
// again and find it gone; the others hear nothing. from is where it stood.
func (s *Service) publishMovedToPlayers(ctx context.Context, campaignID string, e playdb.Encounter, c playdb.Combatant, from *grid.Square) {
	all := live.Event{Audience: live.Audience{Players: true}, Message: combatantMovedMessage(e, c)}
	if c.Kind != kindNPC {
		s.sayOf(ctx)(campaignID, all)
		return
	}
	f, err := s.fogSightOf(ctx, campaignID, e)
	switch {
	case err != nil:
		s.logger.ErrorContext(ctx, "play: cannot work out what the players see in a combat", "error", err)
		s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{Players: true}, Message: encounterChangedMessage(playdb.Encounter{ID: e.ID, Mode: e.Mode})})
	case f == nil:
		s.sayOf(ctx)(campaignID, all)
	default:
		var pre *fogSight
		if memo := fogMemoOf(ctx); memo != nil {
			pre = memo.pre
		}
		sp := s.seenSpace(ctx, e, c)
		ground := s.groundNow(ctx, campaignID, e, sp)
		for _, u := range f.sight.Users() {
			switch {
			case f.seesAny(u, space.SquaresAt(ground, sp, sp.At)):
				s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{UserID: u}, Message: combatantMovedMessage(e, c)})
			case pre != nil && from != nil && pre.seesAny(u, space.SquaresAt(ground, sp, *from)):
				s.sayOf(ctx)(campaignID, live.Event{Audience: live.Audience{UserID: u}, Message: encounterChangedMessage(playdb.Encounter{ID: e.ID, Mode: e.Mode})})
			}
		}
	}
}

// positionChanged is the hook after a combat move that landed (and after the undo
// of one): the fog remembers what it showed and tells the players who see the
// squares. from and to are the squares the combatant left and reached; a combatant
// that had none stands where it was put. A hidden combatant's move is nobody's
// news: telling the players who see its squares would tell them it is there (RN-10).
func (s *Service) positionChanged(ctx context.Context, campaignID string, e playdb.Encounter, c playdb.Combatant, from *grid.Square) {
	if s.fog == nil || e.MapID == nil || !placed(c) || c.Hidden {
		return
	}
	to := squareOfCombatant(c)
	if from == nil {
		from = &to
	}
	if wide, ok := s.fog.(SpreadFogSource); ok && c.Kind == kindNPC { // a player's move is told whole
		if sp := s.seenSpace(ctx, e, c); sp.Side > 1 {
			wide.CombatSpaceMoved(ctx, campaignID, *e.MapID, c.Kind == kindNPC, space.SquaresAt(s.groundNow(ctx, campaignID, e, sp), sp, *from, to))
			return
		}
	}
	s.fog.CombatMoved(ctx, campaignID, *e.MapID, c.Kind == kindNPC, *from, to)
}

// seenSpace is spreadOf for a publisher, which has no combatants at hand: they are read for a rider alone.
func (s *Service) seenSpace(ctx context.Context, e playdb.Encounter, c playdb.Combatant) grid.Space {
	var cs []playdb.Combatant
	if c.MountedOnID != nil {
		var err error
		if cs, err = s.queries.ListCombatants(ctx, e.ID); err != nil {
			s.logger.ErrorContext(ctx, "play: cannot read a rider's mount", "error", err)
		}
	}
	return spreadOf(cs, c, false)
}

// squareOfState is the square a move event's From says the combatant stood on, nil
// when it had none.
func squareOfState(st *moveState) *grid.Square {
	if st == nil || !st.Placed {
		return nil
	}
	return &grid.Square{Col: int(st.Col), Row: int(st.Row)}
}

// groundNow is the terrain a moved creature of more than a square is told of by after the change (RN-10), else zero.
func (s *Service) groundNow(ctx context.Context, campaignID string, e playdb.Encounter, sp grid.Space) grid.Terrain {
	if sp.Side <= 1 {
		return grid.Terrain{}
	}
	t, err := s.terrainOf(ctx, nil, campaignID, e)
	if err != nil {
		s.logger.ErrorContext(ctx, "play: cannot read the terrain a creature stands on", "error", err)
	}
	return t
}

// visibleRevision is the revision a player of a fog map reads: how many events of the
// combat they could see (an event with no NPC in it, one written before the fog, or
// one stamped with them in seen_by). It never goes down, and it does not go up for
// what happens out of their sight, so it cannot be used to count moves in the dark.
func (s *Service) visibleRevision(ctx context.Context, encounterID, userID string) (int32, error) {
	var n int64
	err := s.pool.QueryRow(ctx, `
		SELECT count(*) FROM session_events
		WHERE encounter_id = $1 AND (payload->'fogged' IS NULL OR payload->'seen_by' @> to_jsonb($2::TEXT))`,
		encounterID, userID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count the events a player could see: %w", err)
	}
	return clamp32(int(n), 0, 1<<30), nil
}
