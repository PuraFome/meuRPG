// Package play is about playing a campaign at the table: it starts, ends
// and lists game sessions (PlayService), which is what locks the players'
// sheets (RN-01, MR-006, MR-011), and runs the live session (live.go): the in-app notice that a session is open (RN-06), the
// session's live stream (ADR-0005), the master's correction of the
// characters' vitals (RN-02), each one recorded in session_events
// (ADR-0007), and what the session shows at the table: the current map and
// a gallery image (onscreen.go). Turns and actions are in the combat files
// (combat.go).
//
// Starting a session locks the sheets in the same transaction that opens
// it, through a SheetLocker, and the vitals live in the characters module
// too, reached through a VitalsKeeper: the characters module owns the
// characters tables, so this package never touches them. The campaigns a
// user belongs to come from the campaigns module (CampaignDirectory). The
// maps module checks and reveals the map the master makes current, and
// reads the gallery image the master shows (MapKeeper); the other way
// round, it reads what the session shows and publishes its changes on the
// live stream through OnScreen and Publish (its maps.LiveSession
// interface). cmd/api connects them; no package imports
// another's code.
//
// The SQL lives in queries.sql, and sqlc turns it into package playdb.
// Every write runs inside db.InTx, which retries CockroachDB's serialization
// errors (40001).
package play

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1/playv1connect"
	"github.com/PuraFome/meuRPG/backend/internal/authz"
	"github.com/PuraFome/meuRPG/backend/internal/platform/db"
	"github.com/PuraFome/meuRPG/backend/internal/platform/dice"
	"github.com/PuraFome/meuRPG/backend/internal/platform/nostore"
	"github.com/PuraFome/meuRPG/backend/internal/platform/ratelimit"
	"github.com/PuraFome/meuRPG/backend/internal/platform/wiring"
	"github.com/PuraFome/meuRPG/backend/internal/play/conversation"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/nudge"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// The live stream's timing (docs/operations/README.md). Tests shorten them through
// Config.Live.
const (
	// DefaultHeartbeat: a stream with nothing to say sends a heartbeat this
	// often, so the app can tell a dead stream, and proxies and Cloud Run
	// don't take it for an idle one.
	DefaultHeartbeat = 25 * time.Second
	// DefaultScreenInterval: a TV stream sends at most one `changed` in this time.
	DefaultScreenInterval = 250 * time.Millisecond
	// DefaultRecheck: how often a stream reads the login session and the
	// membership again (ADR-0005).
	DefaultRecheck = 60 * time.Second
	// DefaultMaxLifetime: a stream ends after this long, and the app opens
	// a new one. It bounds what a forgotten tab can hold, and keeps each
	// stream well inside Cloud Run's request timeout. Behind the load balancer
	// it is also how long the stream of a page that went away stays open (the
	// server is not told; see live.DefaultMaxPerUser), holding one of the
	// instance's concurrent requests: 10 minutes keeps that short, at the cost
	// of one reconnection and snapshot read per open page every 10 minutes.
	DefaultMaxLifetime = 10 * time.Minute
)

// LiveConfig sets the live stream's timing. Zero values mean the defaults.
type LiveConfig struct {
	Heartbeat   time.Duration
	Recheck     time.Duration
	MaxLifetime time.Duration
	// Buffer is how many events a stream may fall behind before it is
	// dropped (live.DefaultBuffer).
	Buffer int
	// Idle says that this instance stopped receiving the app's calls (traffic.Meter.Idle): at its
	// next recheck a stream ends with unavailable, and the app reconnects to the active revision. Nil
	// means never.
	Idle func() bool
	// HintAfter schedules the send that ends a hint gate's interval (the puzzles'
	// and the content hint's): after d, run f. Nil is time.AfterFunc. It exists for
	// tests, which use it to know when no trailing hint is still waiting; the
	// server never sets it.
	HintAfter func(d time.Duration, f func())
	// ScreenInterval is the least time between two `changed` events of a TV stream
	// (DefaultScreenInterval).
	ScreenInterval time.Duration
	// ScreenAfter returns a channel that delivers after d, for the TV stream's pause between two
	// `changed` events. Nil is time.After. It exists for tests, which fire it by hand; the server never
	// sets it.
	ScreenAfter func(d time.Duration) <-chan time.Time
	// PassAfter is ScreenAfter for a stream's timer of the reactions it passes by itself (reaction_pass.go). Nil is time.After.
	PassAfter func(d time.Duration) <-chan time.Time
}

// setDefaults fills the timing that was left zero.
func (c *LiveConfig) setDefaults() {
	if c.Heartbeat <= 0 {
		c.Heartbeat = DefaultHeartbeat
	}
	if c.ScreenInterval <= 0 {
		c.ScreenInterval = DefaultScreenInterval
	}
	if c.ScreenAfter == nil {
		c.ScreenAfter = time.After
	}
	if c.PassAfter == nil {
		c.PassAfter = time.After
	}
	if c.Recheck <= 0 {
		c.Recheck = DefaultRecheck
	}
	if c.MaxLifetime <= 0 {
		c.MaxLifetime = DefaultMaxLifetime
	}
}

// Config holds what the play service needs.
type Config struct {
	// Pool is the CockroachDB connection pool. Required.
	Pool *pgxpool.Pool
	// Sheets locks the players' sheets when a session starts. Required.
	Sheets SheetLocker
	// Vitals keeps the characters' vitals. Required.
	Vitals VitalsKeeper
	// Campaigns lists a user's campaigns, for the session notice. Required.
	Campaigns CampaignDirectory
	// Maps checks and reveals the session's current map, reads the image it
	// shows, and gives a combat its grid and tokens. Required.
	Maps MapKeeper
	// Roster says who can fight, for a combat. Required.
	Roster CombatRoster
	// Dice says where a player rolls (RN-18). Required.
	Dice DiceModes
	// Defaults gives the mode of a combat started without one (RN-24, RN-25).
	// Optional: nil means every such combat is on a map.
	Defaults CombatDefaults
	// Terrain gives a combat the walls, difficult terrain and cover of its map
	// (RN-21, D2). Optional: cmd/api sets it with SetTerrain once the maps module
	// exists (the two need each other); nil means open floor.
	Terrain TerrainSource
	// Roller rolls the NPCs' dice and the app's rolls. Required:
	// production passes dice.Crypto{}, tests pass dicetest or a scripted roller.
	Roller dice.Roller
	// Live sets the live stream's timing; the zero value is the defaults.
	Live LiveConfig
	// Messages configures the scene's conversation (MR-051): its display names,
	// its voice and its rate limits. The zero value works: no names, no voice, no limit.
	Messages MessagesConfig
	// FreeRolls limits a user's rolls of the free dice roller (MR-052). Nil: no limit.
	FreeRolls *ratelimit.Limiter
	// Logger receives errors, without personal data. Nil means
	// slog.Default().
	Logger *slog.Logger
	// Now returns the current time. Nil means time.Now.
	Now func() time.Time
	// D20Rerolls lets a d20 be held for "rolar de novo?" when a reroll rule covers it (held_reroll.go). cmd/api turns it
	// on: the web answers the question (held-roll-prompt, held-question). False in a Config that does not set it, so a
	// test can turn it off: the roll then settles as if the player declined, with nothing held or spent.
	D20Rerolls bool
}

// Service implements the PlayService Connect API.
type Service struct {
	pool      *pgxpool.Pool
	queries   *playdb.Queries
	sheets    SheetLocker
	vitals    VitalsKeeper
	campaigns CampaignDirectory
	maps      MapKeeper
	roster    CombatRoster
	dice      DiceModes
	defaults  CombatDefaults
	terrain   TerrainSource
	doors     DoorKeeper // the maps module, when the terrain source is one (SetTerrain)
	fog       FogSource
	traps     TrapBook
	puzzles   puzzleDeps // the puzzles' maps seam and seed source (puzzles.go)
	// staleFor is how long a write whose sight went stale keeps reading it again; a test shortens it.
	staleFor time.Duration
	// afterSightRead is a test hook: it runs between the moment a change reads the
	// sight and the moment it opens its transaction.
	afterSightRead func(encounterID string)
	// afterSessionRead is a test hook: it runs between the moment a write reads the open session without a lock and the moment
	// Service.tx locks it (txOpenOr, onOpenSession).
	afterSessionRead func(campaignID string)
	// afterTrapRead is a test hook: it runs between the moment a firing outside a combat
	// reads where the tokens stand and the moment it opens its transaction.
	afterTrapRead func()
	// dropSend is a test hook: send drops an event for which it returns true, as a send lost after the commit would be.
	// It is swapped while sends run (a gate's timer sends on its own goroutine), so it is read and stored atomically.
	dropSend atomic.Pointer[sendDrop]
	roller   dice.Roller
	logger   *slog.Logger
	now      func() time.Time
	// conditionNames are the SRD conditions' Portuguese names, by key, for the
	// labels the master marks (RN-22).
	conditionNames map[string]string
	// d20Rerolls is Config.D20Rerolls: the rolls are held for the reroll question (held_reroll.go).
	d20Rerolls bool

	// hub fans the live events out to the open streams, in memory: one
	// server instance only (docs/operations/README.md).
	hub  *live.Hub
	live LiveConfig
	// screens counts the TV streams of each campaign on this instance (tablescreen_watch.go).
	screens tvPresence
	// free is the free dice roller's rate limit (free_roll_rpc.go).
	free freeRollDeps
	// nudges remembers when each character was last nudged (nudge.go), in memory.
	nudges nudge.Book
	// msgs is what the scene's conversation needs besides the database (conversation/deps.go).
	msgs *conversation.MessageDeps
	// conversation is the scene's conversation.
	conversation *conversation.Service
}

// namerFor is the Portuguese name of a content key the combat shows, bound to one
// campaign's content: an SRD condition's, or any other key's (a spell's) from the
// content, which is read once for all the names.
func (s *Service) namerFor(ctx context.Context, tx pgx.Tx, campaignID string) (func(key string) string, error) {
	base, err := s.roster.ContentNames(ctx, tx, campaignID)
	if err != nil {
		return nil, err
	}
	return func(key string) string {
		if n, ok := s.conditionNames[key]; ok {
			return n
		}
		return base(key)
	}, nil
}

// namesFor is namerFor for the views, which name what they can: when the content
// cannot be read, the names are only the conditions' (the key is still shown),
// and the failure is logged once, with the error and no names or IDs.
func (s *Service) namesFor(ctx context.Context, campaignID string) func(key string) string {
	namer, err := s.namerFor(ctx, nil, campaignID)
	if err != nil {
		s.logger.WarnContext(ctx, "play: cannot read the content names", "error", err)
		return func(key string) string { return s.conditionNames[key] }
	}
	return namer
}

// The compiler checks that Service implements the handler.
var (
	_ playv1connect.PlayServiceHandler    = (*Service)(nil)
	_ playv1connect.CombatServiceHandler  = (*Service)(nil)
	_ playv1connect.ContestServiceHandler = (*Service)(nil)
	_ playv1connect.CastingServiceHandler = (*Service)(nil)
	_ playv1connect.FeatureServiceHandler = (*Service)(nil)
	_ playv1connect.PuzzleServiceHandler  = (*Service)(nil)
)

// New returns a Service.
func New(cfg Config) (*Service, error) {
	switch {
	case cfg.Pool == nil:
		return nil, errors.New("play: a Pool is required")
	case cfg.Sheets == nil:
		return nil, errors.New("play: Sheets is required")
	case cfg.Vitals == nil:
		return nil, errors.New("play: Vitals is required")
	case cfg.Campaigns == nil:
		return nil, errors.New("play: Campaigns is required")
	case cfg.Maps == nil:
		return nil, errors.New("play: Maps is required")
	case cfg.Roster == nil:
		return nil, errors.New("play: Roster is required")
	case cfg.Dice == nil:
		return nil, errors.New("play: Dice is required")
	case cfg.Roller == nil:
		return nil, errors.New("play: Roller is required")
	}
	s := &Service{
		pool:       cfg.Pool,
		queries:    playdb.New(cfg.Pool),
		sheets:     cfg.Sheets,
		vitals:     clockedVitalsOf(cfg.Vitals, cfg.Pool),
		campaigns:  cfg.Campaigns,
		maps:       cfg.Maps,
		roster:     cfg.Roster,
		dice:       cfg.Dice,
		defaults:   cfg.Defaults,
		terrain:    cfg.Terrain,
		doors:      doorKeeperOf(cfg.Terrain),
		roller:     cfg.Roller,
		logger:     cfg.Logger,
		now:        cfg.Now,
		staleFor:   db.StaleBound,
		hub:        live.New(cfg.Live.Buffer),
		live:       cfg.Live,
		d20Rerolls: cfg.D20Rerolls,
	}
	s.msgs = conversation.NewMessageDeps(cfg.Messages)
	s.conditionNames = map[string]string{}
	for _, c := range cfg.Roster.Conditions() {
		s.conditionNames[c.Key] = c.NamePT
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.conversation = conversation.New(subjectSeam{s}, s.msgs)
	s.free = freeRollDeps{limit: cfg.FreeRolls, hit: ratelimit.NewNotifier(s.logger, "free dice rolls by user")}
	s.puzzles.hints.logger = s.logger
	s.puzzles.hints.after = cfg.Live.HintAfter
	s.live.setDefaults()
	return s, nil
}

// Close ends every open live stream, and refuses new ones. cmd/api calls it
// when the server's graceful shutdown starts: a stream never finishes on
// its own, so the shutdown would otherwise wait for its whole deadline.
// Each app reconnects, to the next server. Closing twice is fine.
func (s *Service) Close() { s.hub.Close() }

// Sessions is what this package needs to know who is calling: an
// interceptor that finds the caller's session, and the authz.Caller that
// reads it back and, for the live stream, reads the session again
// (authz.SessionRechecker). *identity.Service is the real one; tests pass
// a fake.
type Sessions interface {
	// Interceptor finds the caller's session (from the session cookie).
	Interceptor() connect.Interceptor
	authz.SessionRechecker
}

// Mount registers PlayService, CombatService, ContestService, PuzzleService, EncounterService and TableScreenService on a mux. handle is usually
// httpserver.Server.Handle or http.ServeMux.Handle.
//
// sessions tells who is calling (the identity service in production), and
// members tells each caller's role in a campaign (the campaigns service).
// Mount adds, in this order, an interceptor that marks every response
// `Cache-Control: no-store`, the sessions interceptor, and the authz
// interceptor. opts are the Connect options shared by every service.
func (s *Service) Mount(handle func(pattern string, handler http.Handler), sessions Sessions, members authz.MembershipSource, opts ...connect.HandlerOption) {
	// Clip so append copies instead of writing into the caller's array.
	opts = append(slices.Clip(opts), connect.WithInterceptors(
		nostore.Interceptor(),                          // no response is cacheable
		sessions.Interceptor(),                         // who is calling
		authz.Interceptor(sessions, members, s.logger), // what they may do, memoized per request
		heldHintInterceptor(s),                         // a roll that asks tells the master and its roller
		sourceNameInterceptor(s),                       // a roll that names its feature, where it already carries the key
	))
	handle(playv1connect.NewPlayServiceHandler(s, opts...))
	handle(playv1connect.NewCombatServiceHandler(s, opts...))
	handle(playv1connect.NewContestServiceHandler(s, opts...))
	handle(playv1connect.NewResourceServiceHandler(s, opts...))
	handle(playv1connect.NewChargesServiceHandler(s, opts...))
	handle(playv1connect.NewCastingServiceHandler(s, opts...))
	handle(playv1connect.NewFeatureServiceHandler(s, opts...))
	handle(playv1connect.NewPuzzleServiceHandler(s, opts...))
	handle(playv1connect.NewEncounterServiceHandler(s, opts...))
	handle(playv1connect.NewLastingEffectServiceHandler(s, opts...))
	handle(playv1connect.NewFavorServiceHandler(s, opts...))
	handle(playv1connect.NewRevivifyServiceHandler(s, opts...))
	handle(playv1connect.NewReadyServiceHandler(s, opts...))
	handle(playv1connect.NewTableScreenServiceHandler(s, opts...))
	s.conversation.MountVoice(handle, sessions, members)
}

// queriesIn is the queries on the transaction, or on the pool when tx is nil. A
// read made while the caller holds a transaction must use the transaction: a
// read through the pool takes a second connection (see docs/architecture/transactions.md,
// first paragraph).
func (s *Service) queriesIn(tx pgx.Tx) *playdb.Queries {
	if tx == nil {
		return s.queries
	}
	return s.queries.WithTx(tx)
}

// CheckWired fails when a collaborator that cmd/api connects after New is
// still nil (see platform/wiring). A nil fog source is the dangerous one: it
// means "no fog of war", and the players would see the NPCs the master hid.
func (s *Service) CheckWired() error {
	return wiring.Check("play",
		wiring.Dep{Setter: "SetTerrain", Missing: s.terrain == nil},
		wiring.Dep{Setter: "SetTerrain (a DoorKeeper)", Missing: s.doors == nil},
		wiring.Dep{Setter: "SetPuzzleMaps", Missing: s.puzzles.maps == nil},
		wiring.Dep{Setter: "SetFog", Missing: s.fog == nil},
		wiring.Dep{Setter: "SetTraps", Missing: s.traps == nil})
}
