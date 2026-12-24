package play

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"

	"github.com/PuraFome/meuRPG/backend/internal/authz"
	maplink "github.com/PuraFome/meuRPG/backend/internal/maps/link"
	"github.com/PuraFome/meuRPG/backend/internal/platform/conv"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
	"github.com/PuraFome/meuRPG/backend/internal/play/space"
	"github.com/PuraFome/meuRPG/backend/internal/rules/grid"
)

// Combat on a map with the fog of war on (MR-036, RN-10, RN-20). A player sees only the NPC combatants their character sees
// (with "Visão do grupo", the party); an NPC they do not see is, for them, a hidden
// combatant: not in the order, no name, no state, no square, its turn "Vez do
// mestre", and not found when they name it. Players' characters and their
// creatures are never hidden (the party knows where its people are). The master
// sees everyone. A map without the fog shows everyone.
//
// How it is built:
//
//   - The maps module says what each player sees (FogSource.CombatSight); this
//     file turns that into the set of combatants a viewer does not see
//     (combatViewer.unseen), and every place that asked "does the viewer see it?"
//     (combatViewer.sees) gets the fog's answer: the order, the turn, the
//     targets, the pending damage, the reaction prompts, the offers, the move's
//     plan, and the not_found of naming an NPC.
//   - The sight is read before a change opens its transaction (write), never inside
//     it: the maps module asks this one where the combatants stand, and a read of a
//     row the transaction already changed would wait for it. The one read inside
//     it goes through the transaction itself (unseenBy).
//   - The log keeps, with each event, who could see it when it happened
//     (actionEvent.SeenBy): a line stays visible to those who saw its NPCs then, and
//     one they did not see never appears later, whatever the view is now.
//   - The live events that carry a combatant (combatant_moved, turn_changed) go to
//     each player in the form they may see, or as the content-free
//     encounter_changed hint (publishCombatantMoved, publishTurnChanged).

// FogSource is what a combat asks of the maps module's fog of war. The maps module
// implements it (maps.Service) and cmd/api connects it with SetFog. A nil source
// is a world without the fog.
type FogSource interface {
	// CombatSight returns what the players see of the map now, or nil when the map
	// has no fog of war (or is gone). tx is nil for a read through the pool.
	CombatSight(ctx context.Context, tx pgx.Tx, campaignID, mapID string) (maplink.CombatSight, error)
	// CombatMoved tells the fog that a combatant moved on the map: what the move
	// showed is remembered and the players who see either square are told.
	CombatMoved(ctx context.Context, campaignID, mapID string, npc bool, from, to grid.Square)
}

// SpreadFogSource is a FogSource that hears a move of an NPC bigger than one square: every square it left and
// reached, at once.
type SpreadFogSource interface {
	CombatSpaceMoved(ctx context.Context, campaignID, mapID string, npc bool, watch []grid.Square)
}

// SetFog connects the maps module's fog of war. play and maps need each other, so
// cmd/api calls it once maps exists, before the server starts.
func (s *Service) SetFog(f FogSource) { s.fog = f }

// fogSight is the sight of one combat's map, read once and shared: the one a change
// reads before its transaction, and the one a request reads after the commit.
type fogSight struct {
	sight maplink.CombatSight
	// rev is the encounter's revision when the sight was read: a change checks it
	// again once it holds the session lock, and reads the sight again when another
	// change got in between (errSightStale), so what it stamps is what the table
	// looked like when it happened.
	rev int32
}

// fogMemo shares, inside one request, the sights its handler needs after the
// commit: the one read before the change (who could see the old squares) and, once
// asked for, the one read after it. The lines the change wrote are here too, for the
// log's hint.
type fogMemo struct {
	pre     *fogSight
	lines   []actionEvent
	mu      sync.Mutex
	post    *fogSight
	postErr error
	done    bool
}

type fogMemoKey struct{}

// withFogMemo gives a request's context the memo finish and the publishers share.
func withFogMemo(ctx context.Context, pre *fogSight, lines []actionEvent) context.Context {
	return context.WithValue(ctx, fogMemoKey{}, &fogMemo{pre: pre, lines: lines})
}

func fogMemoOf(ctx context.Context) *fogMemo {
	m, _ := ctx.Value(fogMemoKey{}).(*fogMemo)
	return m
}

// fogSightOf reads what the players see of the encounter's map: nil when there is
// no fog on it (nothing to filter), and an error when it cannot be told, which
// fails the request rather than showing a player what they may not see. Inside a
// request that shares a memo (after a change) it is read once. A combat that ended
// has no fog: its summary is the same for every member, and what the master hides
// stays hidden by the combatant's own flag.
func (s *Service) fogSightOf(ctx context.Context, campaignID string, enc playdb.Encounter) (*fogSight, error) {
	if s.fog == nil || enc.MapID == nil || enc.Status == statusEnded {
		return nil, nil
	}
	if memo := fogMemoOf(ctx); memo != nil {
		memo.mu.Lock()
		defer memo.mu.Unlock()
		if !memo.done {
			memo.post, memo.postErr = s.fogSightOfMap(ctx, campaignID, *enc.MapID, enc.Revision)
			memo.done = true
		}
		return memo.post, memo.postErr
	}
	return s.fogSightOfMap(ctx, campaignID, *enc.MapID, enc.Revision)
}

func (s *Service) fogSightOfMap(ctx context.Context, campaignID, mapID string, rev int32) (*fogSight, error) {
	sight, err := s.fog.CombatSight(ctx, nil, campaignID, mapID)
	if err != nil {
		return nil, fmt.Errorf("read what the players see: %w", err)
	}
	if sight == nil {
		return nil, nil
	}
	return &fogSight{sight: sight, rev: rev}, nil
}

// encounterMapOf is the map and the revision of the combat with the id, for a change
// that has not opened its transaction yet; "" when the combat has none or is not the
// campaign's.
func (s *Service) encounterMapOf(ctx context.Context, campaignID, encounterID string) (mapID string, rev int32, err error) {
	var id *string
	err = s.pool.QueryRow(ctx, `
		SELECT e.map_id, e.revision FROM encounters AS e
		JOIN game_sessions AS g ON g.id = e.game_session_id
		WHERE e.id = $1 AND g.campaign_id = $2`, encounterID, campaignID).Scan(&id, &rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", 0, nil
	}
	if err != nil {
		return "", 0, fmt.Errorf("read the combat's map: %w", err)
	}
	return conv.OrZero(id), rev, nil
}

// sightForWrite reads the sight a change needs, with the revision it was read at: nil
// for a change that creates a combat, one whose combat has no map, or a map with no
// fog. The revision is read first, so a change that lands meanwhile shows.
func (s *Service) sightForWrite(ctx context.Context, w combatWrite) (*fogSight, error) {
	id := cmp.Or(w.encounterID, w.sightOf)
	if s.fog == nil || id == "" {
		return nil, nil
	}
	mapID, rev, err := s.encounterMapOf(ctx, w.m.CampaignID, id)
	if err != nil || mapID == "" {
		return nil, err
	}
	f, err := s.fogSightOfMap(ctx, w.m.CampaignID, mapID, rev)
	if err != nil || f == nil {
		return f, err
	}
	// The player's known terrain is read now, outside the transaction, for the plan
	// and the cover of the change.
	if _, err := f.knownTerrain(ctx, nil, viewerOf(w.m)); err != nil {
		return nil, err
	}
	return f, nil
}

// errSightStale says another change got in between the moment the sight was read and
// the moment the transaction held the session lock: write reads the sight again.
var errSightStale = errors.New("the combat changed after the sight was read")

// maxSightTries bounds how often a change reads the sight again.
const maxSightTries = 3

// seesNPC says whether the player sees the NPC combatant. An NPC with no square
// (a combat in setup, an NPC the master has not placed) is seen by no player.
func (f *fogSight) seesNPC(userID string, cs []playdb.Combatant, c playdb.Combatant) bool {
	return placed(c) && f.seesAny(userID, spreadOf(cs, c, false).Squares())
}

// seesAny says whether the player sees one of the squares.
func (f *fogSight) seesAny(userID string, squares []grid.Square) bool {
	return slices.ContainsFunc(squares, func(sq grid.Square) bool { return f.sight.Sees(userID, sq) })
}

// spreadOf is the space the combatant is seen or lit on: as big as it, or as its mount (with all, a hidden mount too),
// on its own square, which may be one it stood on before.
func spreadOf(cs []playdb.Combatant, c playdb.Combatant, all bool) grid.Space {
	size := c.Size
	if m := ridingOn(cs, c); m != nil && c.EncounterID != "" && (all || !m.Hidden) {
		size = m.Size
	}
	s := grid.SpaceOf(grid.Square{}, sizeToGrid[sizeKey(size)])
	if placed(c) {
		s.At = squareOfCombatant(c)
	}
	return space.Apply(s, c.SpaceOff)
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

// unseenFor lists the NPC combatants the player does not see. Players' characters
// and creatures are never in it (D6).
func (f *fogSight) unseenFor(userID string, cs []playdb.Combatant) map[string]bool {
	out := map[string]bool{}
	for _, c := range cs {
		if c.Kind == kindNPC && !f.seesNPC(userID, cs, c) {
			out[c.ID] = true
		}
	}
	return out
}

// unseenByPlayer is unseenFor the player of who, nil with no fog or no player. A rider's player may not see its own mount:
// looking through a familiar the character sees nothing around itself.
func unseenByPlayer(f *fogSight, who playdb.Combatant, cs []playdb.Combatant) map[string]bool {
	if f == nil || who.UserID == nil {
		return nil
	}
	return f.unseenFor(*who.UserID, cs)
}

// unseenByRider is unseenByPlayer for a rider in a change, whose squeeze is its mount's; nil for one on foot or out of a
// change.
func (c *combatTx) unseenByRider(ctx context.Context, who playdb.Combatant) (map[string]bool, error) {
	if c == nil || c.sight == nil || who.MountedOnID == nil {
		return nil, nil
	}
	cs, err := listCombatants(ctx, c)
	if err != nil {
		return nil, err
	}
	return unseenByPlayer(c.sight, who, cs), nil
}

// viewerFor is the viewer of a read outside a change: the caller, with the
// combatants of the fog map they do not see.
func (s *Service) viewerFor(ctx context.Context, m authz.Membership, enc playdb.Encounter, cs []playdb.Combatant) (combatViewer, error) {
	v, _, err := s.viewerWith(ctx, m, enc, cs)
	return v, err
}

// viewerWith is viewerFor that also returns the sight it read (nil for the master
// and for a map without the fog), for a read that needs more of it.
func (s *Service) viewerWith(ctx context.Context, m authz.Membership, enc playdb.Encounter, cs []playdb.Combatant) (combatViewer, *fogSight, error) {
	v := viewerOf(m)
	if v.master {
		return v, nil, nil
	}
	rules, err := s.tableRules(ctx, nil, m.CampaignID)
	if err != nil {
		return v, nil, err
	}
	v.hideDeath, v.showSaveDC = rules.DeathSavesHidden, rules.ShowSaveDC
	f, err := s.fogSightOf(ctx, m.CampaignID, enc)
	if err != nil {
		return v, nil, err
	}
	if f != nil {
		v.unseen, v.sight = f.unseenFor(v.userID, cs), f
	}
	return v, f, nil
}

// viewer is the viewer of a change, inside its transaction: the caller, with the
// combatants of the fog map they do not see, from the sight read before the
// transaction opened. cs are the combatants as the change reads them.
func (c *combatTx) viewer(m authz.Membership, cs []playdb.Combatant) combatViewer {
	v := viewerOf(m)
	v.hideDeath, v.showSaveDC = !v.master && c.rules.DeathSavesHidden, !v.master && c.rules.ShowSaveDC
	if !v.master && c.sight != nil {
		v.unseen, v.sight = c.sight.unseenFor(v.userID, cs), c.sight
	}
	return v
}

// actorSight is the viewer whose eyes pick the targets of an act for the combatant: the master
// acting for a player's character is bound by what that character's player sees (the creatures
// the master hid, the NPCs in the dark of a fog map), as the player is; everyone else sees as
// themselves.
func (c *combatTx) actorSight(v combatViewer, cs []playdb.Combatant, actor playdb.Combatant) combatViewer {
	if actor.Kind != kindPlayer {
		return v
	}
	return c.ownSight(v, cs, actor)
}

// ownSight is what the creature's own player reads: for the master acting on a character or a creature a player plays, that
// player's viewer; everyone else sees as themselves.
func (c *combatTx) ownSight(v combatViewer, cs []playdb.Combatant, who playdb.Combatant) combatViewer {
	if !v.master || who.UserID == nil {
		return v
	}
	return c.playerViewer(*who.UserID, cs)
}

func (c *combatTx) playerViewer(userID string, cs []playdb.Combatant) combatViewer {
	return c.viewer(authz.Membership{CampaignID: c.session.CampaignID, UserID: userID, Role: authz.RolePlayer}, cs)
}

// controllerPool is the combatants whose mounts count in what who's controller is told: the master all, a player those seen (RN-10).
func (c *combatTx) controllerPool(cs []playdb.Combatant, who playdb.Combatant) []playdb.Combatant {
	if who.UserID == nil {
		return cs
	}
	return coverPool(cs, c.playerViewer(*who.UserID, cs))
}

// actorSightFor is actorSight for a read outside a change: it also returns the sight of the
// fog map it read, for a read that needs more of it.
func (s *Service) actorSightFor(ctx context.Context, m authz.Membership, enc playdb.Encounter, cs []playdb.Combatant, v combatViewer, sight *fogSight, actor playdb.Combatant) (combatViewer, *fogSight, error) {
	if !v.master || actor.Kind != kindPlayer || actor.UserID == nil {
		return v, sight, nil
	}
	return s.viewerWith(ctx, authz.Membership{CampaignID: m.CampaignID, UserID: *actor.UserID, Role: authz.RolePlayer}, enc, cs)
}

// ---- the move: what a player plans on ----

// knownTerrain is the terrain the player knows of the map (the squares they see now
// or remember), or nil for the master and for a map without the fog: they plan on
// the real terrain.
func (f *fogSight) knownTerrain(ctx context.Context, tx pgx.Tx, v combatViewer) (*grid.Terrain, error) {
	if f == nil || v.master || v.userID == "" {
		return nil, nil
	}
	known, err := f.sight.KnownTerrain(ctx, tx, v.userID)
	if err != nil {
		return nil, fmt.Errorf("read the terrain the player knows: %w", err)
	}
	return &known, nil
}

// planOn is the terrain a move is planned on: the player's known terrain on a fog
// map, plain floor in the dark (D1), else the real one, except that a player never
// plans on a door the way it is: a locked door looks closed and a secret one is a
// wall (RN-26). The real move runs on the real terrain and is cut short where it
// is blocked, and no refusal ever names a wall, a lock or a creature the player
// does not see. The master plans on everything.
func planOn(v combatViewer, actual grid.Terrain, known *grid.Terrain) grid.Terrain {
	switch {
	case v.master:
		return actual
	case known == nil || known.Grid != actual.Grid:
		return actual.ForPlayers()
	}
	return *known
}

// ---- who sees the mover: opportunity attacks ----

// squareOfState is the square a move event's From says the combatant stood on, nil
// when it had none.
func squareOfState(st *moveState) *grid.Square {
	if st == nil || !st.Placed {
		return nil
	}
	return &grid.Square{Col: int(st.Col), Row: int(st.Row)}
}

// viewerAfter is the viewer to build a change's answer with.
// A replay (the same idempotency key) never ran the change's closure, so its viewer knows nothing of the fog.
// This one is read again from the combat as it stands.
// It is for the member the answer is rendered for: the one who answered a held roll, else the caller (heldViewer).
func (s *Service) viewerAfter(ctx context.Context, m authz.Membership, res combatResult, v combatViewer) (combatViewer, error) {
	if !res.repeated || res.encounterID == "" {
		return v, nil
	}
	viewedBy := heldViewer(ctx, m)
	if viewedBy == m && v.master {
		return v, nil
	}
	enc, err := s.queries.GetEncounterInSession(ctx, playdb.GetEncounterInSessionParams{GameSessionID: res.session.ID, ID: res.encounterID})
	if err != nil {
		return v, fmt.Errorf("find the encounter: %w", err)
	}
	cs, err := s.queries.ListCombatants(ctx, enc.ID)
	if err != nil {
		return v, fmt.Errorf("list the combatants: %w", err)
	}
	return s.viewerFor(ctx, viewedBy, enc, cs)
}
