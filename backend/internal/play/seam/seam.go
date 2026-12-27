// Package seam holds the interfaces between play and a subject, a subpackage of play that does one thing of the live session.
// It never imports play.
package seam

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	playv1 "github.com/PuraFome/meuRPG/backend/gen/meurpg/play/v1"
	"github.com/PuraFome/meuRPG/backend/internal/play/link"
	"github.com/PuraFome/meuRPG/backend/internal/play/live"
	"github.com/PuraFome/meuRPG/backend/internal/play/playdb"
)

// Play is what a subject takes from play. A subject keeps at New what play never changes after New (the queries, the logger, the
// roster and the images), so a swap that a test makes later does not reach it; Now is read at each call.
type Play interface {
	Queries() *playdb.Queries
	Logger() *slog.Logger
	Now() time.Time
	Roster() Roster
	Images() Images
	// TxOpen runs fn in the funnel on the campaign's open session, and refuses with NO_OPEN_SESSION when there is none.
	TxOpen(ctx context.Context, campaignID string, fn func(tx pgx.Tx, h Hints, session playdb.GameSession) error) error
	// TxOrNone runs fn in the funnel on the open session, or in a plain transaction, with sessionID "", when there is none:
	// the hints given then are dropped, so an After step never runs.
	TxOrNone(ctx context.Context, campaignID string, fn func(tx pgx.Tx, h Hints, sessionID string) error) error
	// Send sends ev to the campaign's streams now, with no write, and returns how many subscriptions received it.
	Send(campaignID string, ev live.Event) int
	// DBError maps an error from the database to the Connect error the client gets.
	DBError(ctx context.Context, action string, err error) error
	// PrepareShownImage returns the image to show (none for nil), the files of its copy and the id to show.
	PrepareShownImage(ctx context.Context, campaignID string, imageID *string) (*playv1.ShownImage, ShownCopy, *string, error)
}

// Hints is what a write in the funnel tells the live streams once it is saved.
type Hints interface {
	// Touch marks a write that sends no event but still changes what the screens show.
	Touch()
	// Replay marks the attempt as the repeat of a write already made.
	Replay()
	// After collects a step that runs once the transaction has committed, which sends through say.
	After(fn func(ctx context.Context, say SayFn))
}

// SayFn is what an after-commit step sends through: it stamps the event with the session's number.
type SayFn = func(campaignID string, ev live.Event)

// Roster tells who can fight and with which numbers (play.CombatRoster).
type Roster interface {
	// CombatCharacters returns those of ids that are living characters of the campaign.
	CombatCharacters(ctx context.Context, tx pgx.Tx, campaignID string, ids []string) ([]link.Character, error)
	// CombatParty returns the campaign's living, active player characters, oldest first.
	CombatParty(ctx context.Context, tx pgx.Tx, campaignID string) ([]link.Character, error)
}

// Images reads the campaign's gallery (play.MapKeeper).
type Images interface {
	// ShownImage returns the campaign's gallery image imageID as the session shows it, or a `not_found` Connect error.
	ShownImage(ctx context.Context, campaignID, imageID string) (*playv1.ShownImage, error)
}

// ImagesPath is where package maps serves the gallery's images (maps.ImagesPath).
const ImagesPath = "/images/"

// ShownCopy is a copy of a gallery image made to show it, not yet in the gallery
// (see play.MapKeeper.PrepareShow).
type ShownCopy = interface {
	// Insert adds the copy's gallery row inside tx and returns the image to show:
	// the copy, or the one another show committed first (created false: the
	// caller then discards these files, as when the show does not happen).
	Insert(ctx context.Context, tx pgx.Tx) (id string, created bool, err error)
	Discard(ctx context.Context)
}
